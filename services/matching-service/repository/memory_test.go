package repository_test

import (
	"testing"

	"github.com/sskorolev/freelance-marketplace/services/matching-service/domain"
	"github.com/sskorolev/freelance-marketplace/services/matching-service/repository"
)

func TestGetByTaskID_found(t *testing.T) {
	repo := repository.NewMemoryMatchRepository()
	matchID, _ := repo.CreatePendingIfAbsent("task-42")
	repo.CompleteWithEvent(matchID, []domain.MatchCandidate{
		{WorkerID: "w1", Name: "Alice", Score: 4.5},
	}, []byte(`{}`), "match.found")

	result, err := repo.GetByTaskID("task-42")
	if err != nil { t.Fatalf("unexpected error: %v", err) }
	if result.TaskID != "task-42" { t.Fatalf("expected task-42, got %q", result.TaskID) }
	if len(result.Candidates) != 1 || result.Candidates[0].WorkerID != "w1" {
		t.Fatal("wrong candidates in result")
	}
}

func TestGetByTaskID_notFound(t *testing.T) {
	repo := repository.NewMemoryMatchRepository()
	_, err := repo.GetByTaskID("nonexistent")
	if err == nil { t.Fatal("expected error for nonexistent task") }
}

func TestAppendOutboxEvent_publishedByPoller(t *testing.T) {
	repo := repository.NewMemoryMatchRepository()
	repo.AppendOutboxEvent("test.subject", []byte(`{"key":"value"}`))

	events := repo.PollEvents()
	if len(events) != 1 { t.Fatalf("expected 1 event, got %d", len(events)) }
	if events[0].Subject != "test.subject" { t.Fatalf("expected subject test.subject, got %q", events[0].Subject) }
}
