package usecase

import (
	"encoding/json"
	"testing"

	"github.com/sskorolev/freelance-marketplace/services/task-service/domain"
	"github.com/sskorolev/freelance-marketplace/services/task-service/repository"
)

func TestRejectTaskOfferWithinLimitPublishesReassignmentEvent(t *testing.T) {
	repo := repository.NewMemoryTaskRepository()
	uc := NewTaskUseCase(repo)

	task := &domain.Task{
		ID:               "task-r1",
		Description:      "Need plumber",
		ClientID:         "client-1",
		City:             "Moscow",
		Status:           domain.TaskStatusAssigned,
		AssignedWorkerID: "worker-1",
		AttemptedWorkerIDs: []string{"worker-1"},
	}
	if err := repo.SaveWithEvents(task, nil); err != nil {
		t.Fatalf("seed task: %v", err)
	}

	updated, err := uc.RejectTaskOffer(task.ID, "worker-1")
	if err != nil {
		t.Fatalf("RejectTaskOffer: %v", err)
	}

	if updated.Status != domain.TaskStatusOpen {
		t.Fatalf("status = %q, want %q", updated.Status, domain.TaskStatusOpen)
	}
	if updated.ReassignmentCount != 1 {
		t.Fatalf("reassignment_count = %d, want 1", updated.ReassignmentCount)
	}

	events := repo.PollEvents()
	if len(events) != 1 {
		t.Fatalf("events = %d, want 1", len(events))
	}
	if events[0].Subject != domain.TaskOfferRejectedSubject {
		t.Fatalf("subject = %q, want %q", events[0].Subject, domain.TaskOfferRejectedSubject)
	}

	var payload domain.TaskOfferRejectedEvent
	if err := json.Unmarshal(events[0].Payload, &payload); err != nil {
		t.Fatalf("unmarshal payload: %v", err)
	}
	if payload.ReassignmentCount != 1 {
		t.Fatalf("payload reassignment_count = %d, want 1", payload.ReassignmentCount)
	}
	if len(payload.AttemptedWorkerIDs) != 1 || payload.AttemptedWorkerIDs[0] != "worker-1" {
		t.Fatalf("attempted_worker_ids = %#v, want [worker-1]", payload.AttemptedWorkerIDs)
	}
}

func TestRejectTaskOfferAtLimitFailsTaskAndPublishesFailureEvent(t *testing.T) {
	repo := repository.NewMemoryTaskRepository()
	uc := NewTaskUseCase(repo)

	task := &domain.Task{
		ID:                 "task-r2",
		Description:        "Need electrician",
		ClientID:           "client-2",
		City:               "Moscow",
		Status:             domain.TaskStatusAssigned,
		AssignedWorkerID:   "worker-4",
		ReassignmentCount:  domain.MaxReassignments,
		AttemptedWorkerIDs: []string{"worker-1", "worker-2", "worker-3", "worker-4"},
	}
	if err := repo.SaveWithEvents(task, nil); err != nil {
		t.Fatalf("seed task: %v", err)
	}

	updated, err := uc.RejectTaskOffer(task.ID, "worker-4")
	if err != nil {
		t.Fatalf("RejectTaskOffer: %v", err)
	}

	if updated.Status != domain.TaskStatusFailed {
		t.Fatalf("status = %q, want %q", updated.Status, domain.TaskStatusFailed)
	}
	if updated.ReassignmentCount != domain.MaxReassignments+1 {
		t.Fatalf("reassignment_count = %d, want %d", updated.ReassignmentCount, domain.MaxReassignments+1)
	}

	events := repo.PollEvents()
	if len(events) != 1 {
		t.Fatalf("events = %d, want 1", len(events))
	}
	if events[0].Subject != domain.TaskReassignmentFailedSubject {
		t.Fatalf("subject = %q, want %q", events[0].Subject, domain.TaskReassignmentFailedSubject)
	}
}

func TestApplyMatchNoneFoundFailsCurrentAttempt(t *testing.T) {
	repo := repository.NewMemoryTaskRepository()
	uc := NewTaskUseCase(repo)

	task := &domain.Task{
		ID:                "task-r3",
		Description:       "Need painter",
		ClientID:          "client-3",
		City:              "Kazan",
		Status:            domain.TaskStatusOpen,
		ReassignmentCount: 2,
	}
	if err := repo.SaveWithEvents(task, nil); err != nil {
		t.Fatalf("seed task: %v", err)
	}

	err := uc.ApplyMatchNoneFound(domain.MatchNoneFoundEvent{
		TaskID:            task.ID,
		ClientID:          task.ClientID,
		ReassignmentCount: 2,
	})
	if err != nil {
		t.Fatalf("ApplyMatchNoneFound: %v", err)
	}

	stored, err := repo.GetByID(task.ID)
	if err != nil {
		t.Fatalf("GetByID: %v", err)
	}
	if stored.Status != domain.TaskStatusFailed {
		t.Fatalf("status = %q, want %q", stored.Status, domain.TaskStatusFailed)
	}

	events := repo.PollEvents()
	if len(events) != 1 {
		t.Fatalf("events = %d, want 1", len(events))
	}
	if events[0].Subject != domain.TaskReassignmentFailedSubject {
		t.Fatalf("subject = %q, want %q", events[0].Subject, domain.TaskReassignmentFailedSubject)
	}
}
