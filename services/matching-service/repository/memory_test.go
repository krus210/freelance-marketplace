package repository

import (
	"testing"

	"github.com/sskorolev/freelance-marketplace/services/matching-service/domain"
)

func TestGetByTaskID_Found(t *testing.T) {
	repo := NewMemoryMatchRepository()
	matchID, _ := repo.CreatePendingIfAbsent("task-100")
	candidates := []domain.MatchCandidate{{WorkerID: "w1", Score: 4.5}}
	repo.CompleteWithEvent(matchID, candidates, []byte("{}"), "match.found")

	result, err := repo.GetByTaskID("task-100")
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if result.TaskID != "task-100" {
		t.Errorf("expected task_id 'task-100', got %q", result.TaskID)
	}
}

func TestGetByTaskID_NotFound(t *testing.T) {
	repo := NewMemoryMatchRepository()
	_, err := repo.GetByTaskID("nonexistent")
	if err == nil {
		t.Fatal("expected error for nonexistent task")
	}
}

func TestAddRejectedWorker_New(t *testing.T) {
	repo := NewMemoryMatchRepository()
	matchID, _ := repo.CreatePendingIfAbsent("task-200")
	repo.CompleteWithEvent(matchID, []domain.MatchCandidate{{WorkerID: "w1"}}, []byte("{}"), "match.found")

	added := repo.AddRejectedWorker(matchID, "w1")
	if !added {
		t.Error("expected worker to be added (first time)")
	}
}

func TestAddRejectedWorker_Duplicate(t *testing.T) {
	repo := NewMemoryMatchRepository()
	matchID, _ := repo.CreatePendingIfAbsent("task-300")
	repo.CompleteWithEvent(matchID, []domain.MatchCandidate{{WorkerID: "w1"}}, []byte("{}"), "match.found")

	repo.AddRejectedWorker(matchID, "w1")
	added := repo.AddRejectedWorker(matchID, "w1")
	if added {
		t.Error("expected worker to NOT be added (duplicate)")
	}
}

func TestAddEvent(t *testing.T) {
	repo := NewMemoryMatchRepository()
	repo.AddEvent([]byte("payload"), "task.failed")
	events := repo.PollEvents()
	if len(events) != 1 {
		t.Fatalf("expected 1 event, got %d", len(events))
	}
	if events[0].Subject != "task.failed" {
		t.Errorf("expected subject 'task.failed', got %q", events[0].Subject)
	}
}
