package usecase_test

import (
	"encoding/json"
	"testing"

	"github.com/sskorolev/freelance-marketplace/services/task-service/domain"
	"github.com/sskorolev/freelance-marketplace/services/task-service/usecase"
)

type fakeTaskRepo struct {
	tasks       map[string]*domain.Task
	outbox      []fakeEvent
	declinedSet map[string]bool
}

type fakeEvent struct {
	subject string
	payload []byte
}

func newFakeRepo(tasks ...*domain.Task) *fakeTaskRepo {
	r := &fakeTaskRepo{
		tasks:       make(map[string]*domain.Task),
		declinedSet: make(map[string]bool),
	}
	for _, t := range tasks {
		cp := *t
		r.tasks[t.ID] = &cp
	}
	return r
}

func (r *fakeTaskRepo) NextID() string { return "task-test" }

func (r *fakeTaskRepo) CreateWithEvent(task *domain.Task, subject string, payload []byte) error {
	cp := *task
	r.tasks[task.ID] = &cp
	r.outbox = append(r.outbox, fakeEvent{subject, payload})
	return nil
}

func (r *fakeTaskRepo) GetByID(id string) (*domain.Task, error) {
	t, ok := r.tasks[id]
	if !ok {
		return nil, domain.ErrNotFound
	}
	cp := *t
	return &cp, nil
}

func (r *fakeTaskRepo) List(clientID string) ([]domain.Task, error) {
	var ts []domain.Task
	for _, t := range r.tasks {
		if clientID == "" || t.ClientID == clientID {
			ts = append(ts, *t)
		}
	}
	return ts, nil
}

func (r *fakeTaskRepo) UpdateTask(task *domain.Task) error {
	if _, ok := r.tasks[task.ID]; !ok {
		return domain.ErrNotFound
	}
	cp := *task
	r.tasks[task.ID] = &cp
	return nil
}

func (r *fakeTaskRepo) UpdateWithEvent(task *domain.Task, subject string, payload []byte) error {
	if _, ok := r.tasks[task.ID]; !ok {
		return domain.ErrNotFound
	}
	cp := *task
	r.tasks[task.ID] = &cp
	r.outbox = append(r.outbox, fakeEvent{subject, payload})
	return nil
}

func (r *fakeTaskRepo) IsDeclined(taskID, workerID string) bool {
	return r.declinedSet[taskID+":"+workerID]
}

func (r *fakeTaskRepo) DeclineAndPublish(taskID, workerID string, updatedTask *domain.Task, subject string, payload []byte) (bool, error) {
	key := taskID + ":" + workerID
	if r.declinedSet[key] {
		return true, nil
	}
	if _, ok := r.tasks[taskID]; !ok {
		return false, domain.ErrNotFound
	}
	cp := *updatedTask
	r.tasks[taskID] = &cp
	r.declinedSet[key] = true
	r.outbox = append(r.outbox, fakeEvent{subject, payload})
	return false, nil
}

func assignedTask(id, workerID string, count int32) *domain.Task {
	return &domain.Task{
		ID:                id,
		Description:       "fix something",
		ClientID:          "client-1",
		City:              "Moscow",
		CityID:            "city-1",
		Status:            usecase.StatusAssigned,
		AssignedWorkerID:  workerID,
		ReassignmentCount: count,
	}
}

func TestEC001_NoInitialCandidates(t *testing.T) {
	task := &domain.Task{
		ID: "t1", ClientID: "c1", CityID: "city-1",
		Status: usecase.StatusOpen, ReassignmentCount: 0,
	}
	repo := newFakeRepo(task)
	uc := usecase.NewTaskUseCase(repo)

	err := uc.HandleMatchExhausted("t1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	got, _ := repo.GetByID("t1")
	if got.Status != usecase.StatusFailed {
		t.Errorf("expected status=failed, got %q", got.Status)
	}
	if len(repo.outbox) == 0 || repo.outbox[0].subject != usecase.SubjectTaskFailed {
		t.Error("expected task.failed outbox event")
	}
}

func TestEC002_WrongWorkerDeclines(t *testing.T) {
	repo := newFakeRepo(assignedTask("t1", "worker-A", 0))
	uc := usecase.NewTaskUseCase(repo)

	_, err := uc.DeclineOffer("t1", "worker-B", "not interested")
	if err == nil {
		t.Fatal("expected error for wrong worker, got nil")
	}
}

func TestEC003_DeclineFailedTask(t *testing.T) {
	task := assignedTask("t1", "worker-A", 0)
	task.Status = usecase.StatusFailed
	repo := newFakeRepo(task)
	uc := usecase.NewTaskUseCase(repo)

	_, err := uc.DeclineOffer("t1", "worker-A", "reason")
	if err == nil {
		t.Fatal("expected error declining failed task, got nil")
	}
}

func TestEC011_DuplicateDecline(t *testing.T) {
	repo := newFakeRepo(assignedTask("t1", "worker-A", 0))
	uc := usecase.NewTaskUseCase(repo)

	ok1, err := uc.DeclineOffer("t1", "worker-A", "reason")
	if err != nil {
		t.Fatalf("first decline error: %v", err)
	}
	if !ok1 {
		t.Error("expected ok=true on first decline")
	}
	evtCount := len(repo.outbox)

	ok2, err := uc.DeclineOffer("t1", "worker-A", "reason")
	if err != nil {
		t.Fatalf("duplicate decline error: %v", err)
	}
	if !ok2 {
		t.Error("expected ok=true on duplicate decline")
	}
	if len(repo.outbox) != evtCount {
		t.Error("duplicate decline must not emit additional outbox events")
	}
}

func TestEC012_LimitExceeded(t *testing.T) {
	// ReassignmentCount==3 means 3 reassignments already happened (attempt 1,2,3 assigned).
	// Check is BEFORE increment: 3 >= MaxReassignments(3) → task.failed without incrementing.
	repo := newFakeRepo(assignedTask("t1", "worker-A", 3))
	uc := usecase.NewTaskUseCase(repo)

	_, err := uc.DeclineOffer("t1", "worker-A", "reason")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	got, _ := repo.GetByID("t1")
	if got.Status != usecase.StatusFailed {
		t.Errorf("expected status=failed, got %q", got.Status)
	}
	if len(repo.outbox) == 0 || repo.outbox[0].subject != usecase.SubjectTaskFailed {
		t.Error("expected task.failed outbox event")
	}
}

// TestEC012_FullReassignmentSequence verifies that exactly 3 reassignments happen
// (4 total offers) before task.failed is emitted on the 4th decline.
func TestEC012_FullReassignmentSequence(t *testing.T) {
	repo := newFakeRepo(assignedTask("t1", "worker-A", 0))
	uc := usecase.NewTaskUseCase(repo)

	workers := []string{"worker-A", "worker-B", "worker-C", "worker-D"}
	for i, w := range workers {
		// Simulate assignment (except the first which is already seeded)
		if i > 0 {
			task, _ := repo.GetByID("t1")
			task.Status = usecase.StatusAssigned
			task.AssignedWorkerID = w
			repo.UpdateTask(task)
		}

		ok, err := uc.DeclineOffer("t1", w, "reason")
		if err != nil {
			t.Fatalf("decline %d error: %v", i+1, err)
		}
		if !ok {
			t.Errorf("decline %d: expected ok=true", i+1)
		}
	}

	got, _ := repo.GetByID("t1")
	if got.Status != usecase.StatusFailed {
		t.Errorf("expected failed after 4 declines, got %q", got.Status)
	}

	// 3 offer.declined + 1 task.failed
	var offerDeclined, taskFailed int
	for _, ev := range repo.outbox {
		switch ev.subject {
		case usecase.SubjectOfferDeclined:
			offerDeclined++
		case usecase.SubjectTaskFailed:
			taskFailed++
		}
	}
	if offerDeclined != 3 {
		t.Errorf("expected 3 offer.declined events (3 reassignments), got %d", offerDeclined)
	}
	if taskFailed != 1 {
		t.Errorf("expected 1 task.failed event, got %d", taskFailed)
	}
}

func TestEC013_StatusResetToOpen(t *testing.T) {
	repo := newFakeRepo(assignedTask("t1", "worker-A", 0))
	uc := usecase.NewTaskUseCase(repo)

	ok, err := uc.DeclineOffer("t1", "worker-A", "reason")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !ok {
		t.Error("expected ok=true")
	}
	got, _ := repo.GetByID("t1")
	if got.Status != usecase.StatusOpen {
		t.Errorf("expected status=open, got %q", got.Status)
	}
	if got.ReassignmentCount != 1 {
		t.Errorf("expected reassignment_count=1, got %d", got.ReassignmentCount)
	}
	if len(repo.outbox) == 0 {
		t.Fatal("expected outbox event")
	}
	var payload map[string]interface{}
	if err := json.Unmarshal(repo.outbox[0].payload, &payload); err != nil {
		t.Fatalf("invalid payload: %v", err)
	}
	if repo.outbox[0].subject != usecase.SubjectOfferDeclined {
		t.Errorf("expected subject offer.declined, got %q", repo.outbox[0].subject)
	}
}
