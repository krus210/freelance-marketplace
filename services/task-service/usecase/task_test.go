package usecase_test

import (
	"fmt"
	"sync"
	"testing"

	"github.com/sskorolev/freelance-marketplace/services/task-service/domain"
	"github.com/sskorolev/freelance-marketplace/services/task-service/usecase"
)

type fakeRepo struct {
	mu     sync.Mutex
	tasks  map[string]*domain.Task
	events []string
}

func newFakeRepo(tasks ...*domain.Task) *fakeRepo {
	r := &fakeRepo{tasks: make(map[string]*domain.Task)}
	for _, t := range tasks {
		cp := *t
		r.tasks[t.ID] = &cp
	}
	return r
}

func (r *fakeRepo) NextID() string { return "new-id" }

func (r *fakeRepo) CreateWithEvent(task *domain.Task, subject string, payload []byte) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	cp := *task
	r.tasks[task.ID] = &cp
	return nil
}

func (r *fakeRepo) GetByID(id string) (*domain.Task, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	t, ok := r.tasks[id]
	if !ok {
		return nil, fmt.Errorf("not found")
	}
	cp := *t
	cp.RejectedWorkerIDs = append([]string(nil), t.RejectedWorkerIDs...)
	return &cp, nil
}

func (r *fakeRepo) List(clientID string) ([]domain.Task, error) { return nil, nil }

func (r *fakeRepo) UpdateWithEvent(task *domain.Task, subject string, payload []byte) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	cp := *task
	cp.RejectedWorkerIDs = append([]string(nil), task.RejectedWorkerIDs...)
	r.tasks[task.ID] = &cp
	if subject != "" {
		r.events = append(r.events, subject)
	}
	return nil
}

func (r *fakeRepo) Update(task *domain.Task) error {
	return r.UpdateWithEvent(task, "", nil)
}

func TestRecordRejection_incrementsCount(t *testing.T) {
	task := &domain.Task{ID: "t1", Status: domain.TaskStatusOpen}
	repo := newFakeRepo(task)
	uc := usecase.NewTaskUseCase(repo)

	count, status, err := uc.RecordRejection("t1", "w1")
	if err != nil { t.Fatalf("unexpected error: %v", err) }
	if count != 1 { t.Fatalf("expected count 1, got %d", count) }
	if status != domain.TaskStatusOpen { t.Fatalf("expected status open, got %q", status) }
}

func TestRecordRejection_idempotent(t *testing.T) {
	task := &domain.Task{ID: "t1", Status: domain.TaskStatusOpen}
	repo := newFakeRepo(task)
	uc := usecase.NewTaskUseCase(repo)

	uc.RecordRejection("t1", "w1")
	count, _, err := uc.RecordRejection("t1", "w1")
	if err != nil { t.Fatalf("unexpected error: %v", err) }
	if count != 1 { t.Fatalf("expected count still 1 after duplicate, got %d", count) }
}

func TestRecordRejection_failsTaskAfterThreeRejections(t *testing.T) {
	task := &domain.Task{ID: "t1", ClientID: "c1", Status: domain.TaskStatusOpen}
	repo := newFakeRepo(task)
	uc := usecase.NewTaskUseCase(repo)

	for _, wid := range []string{"w1", "w2", "w3"} {
		uc.RecordRejection("t1", wid)
	}
	_, taskStatus, err := uc.RecordRejection("t1", "w4")
	if err != nil { t.Fatalf("unexpected error: %v", err) }
	if taskStatus != domain.TaskStatusFailed { t.Fatalf("expected status failed, got %q", taskStatus) }

	found := false
	for _, e := range repo.events {
		if e == "task.failed" { found = true }
	}
	if !found { t.Fatal("expected task.failed outbox event to be emitted") }
}

func TestRecordRejection_alreadyFailed(t *testing.T) {
	task := &domain.Task{ID: "t1", Status: domain.TaskStatusFailed, ReassignmentCount: 4}
	repo := newFakeRepo(task)
	uc := usecase.NewTaskUseCase(repo)

	count, status, err := uc.RecordRejection("t1", "w1")
	if err != nil { t.Fatalf("unexpected error: %v", err) }
	if status != domain.TaskStatusFailed { t.Fatalf("expected failed status, got %q", status) }
	if count != 4 { t.Fatalf("expected count unchanged at 4, got %d", count) }
}
