package usecase_test

import (
	"testing"

	"github.com/sskorolev/freelance-marketplace/services/notification-service/domain"
	"github.com/sskorolev/freelance-marketplace/services/notification-service/usecase"
)

// fakeRepo satisfies IDGenerator + DedupStore + TaskFailedStore.
type fakeRepo struct {
	seq         int
	processed   map[string]bool
	failedTasks map[string]bool
}

func newFakeRepo() *fakeRepo {
	return &fakeRepo{
		processed:   make(map[string]bool),
		failedTasks: make(map[string]bool),
	}
}

func (r *fakeRepo) NextID() string {
	r.seq++
	return "n"
}

func (r *fakeRepo) MarkProcessed(key string) bool {
	if r.processed[key] {
		return false
	}
	r.processed[key] = true
	return true
}

func (r *fakeRepo) IsTaskFailed(taskID string) bool { return r.failedTasks[taskID] }
func (r *fakeRepo) MarkTaskFailed(taskID string)    { r.failedTasks[taskID] = true }

func newUC(r *fakeRepo) *usecase.NotificationUseCase {
	return usecase.NewNotificationUseCase(r, r, r)
}

// EC010: missing client_id is handled gracefully — worker offer is still sent, no error returned.
func TestEC010_MissingClientID(t *testing.T) {
	r := newFakeRepo()
	uc := newUC(r)

	err := uc.HandleMatchFound(domain.MatchFoundEvent{
		MatchID:  "m1",
		TaskID:   "t1",
		WorkerID: "w1",
		ClientID: "", // missing — graceful degradation, not an error
	})

	if err != nil {
		t.Fatalf("expected no error for missing client_id, got: %v", err)
	}
	// Worker offer was still processed (MatchID deduped).
	if !r.processed["m1"] {
		t.Error("match m1 should be marked processed even when client_id is absent")
	}
}

// EC014: dedup uses MatchID only — no TaskID fallback
func TestEC014_NoDedupFallbackToTaskID(t *testing.T) {
	r := newFakeRepo()
	uc := newUC(r)

	// First call with match-1/task-1
	err := uc.HandleMatchFound(domain.MatchFoundEvent{
		MatchID:  "match-1",
		TaskID:   "task-1",
		WorkerID: "w1",
		ClientID: "c1",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Second call with different match-id, same task-id — must NOT be deduped
	err = uc.HandleMatchFound(domain.MatchFoundEvent{
		MatchID:  "match-2",
		TaskID:   "task-1",
		WorkerID: "w2",
		ClientID: "c1",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Both match-1 and match-2 must have been marked as processed
	if !r.processed["match-1"] {
		t.Error("match-1 should be marked processed")
	}
	if !r.processed["match-2"] {
		t.Error("match-2 should be marked processed (no taskID dedup)")
	}
}

// EC015: duplicate task.failed is idempotent
func TestEC015_DuplicateTaskFailed(t *testing.T) {
	r := newFakeRepo()
	uc := newUC(r)

	ev := domain.TaskFailedEvent{TaskID: "t1", ClientID: "c1", Reason: "exhausted"}

	if err := uc.HandleTaskFailed(ev); err != nil {
		t.Fatalf("first call: unexpected error: %v", err)
	}
	if err := uc.HandleTaskFailed(ev); err != nil {
		t.Fatalf("second call (duplicate): unexpected error: %v", err)
	}

	if !r.failedTasks["t1"] {
		t.Error("task t1 should be marked failed")
	}
}

// Attempt>0 with client_id: worker offer AND client notification path is exercised (no error).
func TestM1_ReassignmentClientNotification(t *testing.T) {
	r := newFakeRepo()
	uc := newUC(r)

	err := uc.HandleMatchFound(domain.MatchFoundEvent{
		MatchID:  "m2",
		TaskID:   "t1",
		WorkerID: "w2",
		ClientID: "c1",
		Attempt:  1, // reassignment
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !r.processed["m2"] {
		t.Error("m2 should be marked processed")
	}
}

// HandleTaskFailed with missing client_id returns error
func TestEC015b_TaskFailedMissingClientID(t *testing.T) {
	r := newFakeRepo()
	uc := newUC(r)

	err := uc.HandleTaskFailed(domain.TaskFailedEvent{TaskID: "t1", ClientID: ""})
	if err == nil {
		t.Fatal("expected error for missing client_id, got nil")
	}
}
