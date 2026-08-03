package usecase

import (
	"testing"

	"github.com/sskorolev/freelance-marketplace/services/notification-service/domain"
)

type recordingRepo struct {
	next      int
	processed []string
}

func (r *recordingRepo) NextID() string {
	r.next++
	return "notif-x"
}

func (r *recordingRepo) MarkProcessed(key string) bool {
	for _, p := range r.processed {
		if p == key {
			return false
		}
	}
	r.processed = append(r.processed, key)
	return true
}

type capturedCall struct {
	notifType   string
	recipientID string
	title       string
}

type recordingSender struct {
	calls []capturedCall
}

func (s *recordingSender) Send(notifType, recipientID, title string) (string, bool) {
	s.calls = append(s.calls, capturedCall{
		notifType:   notifType,
		recipientID: recipientID,
		title:       title,
	})
	return "id", true
}

func newTestUseCase(sender Sender) *NotificationUseCase {
	repo := &recordingRepo{}
	uc := NewNotificationUseCase(repo, repo)
	uc.sender = sender
	return uc
}

func TestHandleTaskReassigned_WithClientID(t *testing.T) {
	sender := &recordingSender{}
	uc := newTestUseCase(sender)

	uc.HandleTaskReassigned(domain.TaskReassignedEvent{
		TaskID:      "task-1",
		ClientID:    "client-1",
		NewWorkerID: "W2",
		Attempt:     2,
	})

	if len(sender.calls) != 1 {
		t.Fatalf("expected 1 notification, got %d", len(sender.calls))
	}
	got := sender.calls[0]
	if got.recipientID != "client-1" {
		t.Errorf("recipient = %q, want client-1", got.recipientID)
	}
	if got.notifType != "task.reassigned" {
		t.Errorf("type = %q, want task.reassigned", got.notifType)
	}
}

func TestHandleTaskReassigned_NoClientID(t *testing.T) {
	sender := &recordingSender{}
	uc := newTestUseCase(sender)

	uc.HandleTaskReassigned(domain.TaskReassignedEvent{
		TaskID:      "task-1",
		ClientID:    "",
		NewWorkerID: "W2",
	})

	if len(sender.calls) != 0 {
		t.Errorf("expected 0 notifications, got %d", len(sender.calls))
	}
}

func TestHandleTaskFailed_WithClientID(t *testing.T) {
	sender := &recordingSender{}
	uc := newTestUseCase(sender)

	uc.HandleTaskFailed(domain.TaskFailedEvent{
		TaskID:   "task-1",
		ClientID: "client-1",
		Reason:   "rejected_max_times",
	})

	if len(sender.calls) != 1 {
		t.Fatalf("expected 1 notification, got %d", len(sender.calls))
	}
	got := sender.calls[0]
	if got.recipientID != "client-1" {
		t.Errorf("recipient = %q, want client-1", got.recipientID)
	}
	if got.notifType != "task.failed" {
		t.Errorf("type = %q, want task.failed", got.notifType)
	}
}

func TestHandleTaskFailed_NoClientID(t *testing.T) {
	sender := &recordingSender{}
	uc := newTestUseCase(sender)

	uc.HandleTaskFailed(domain.TaskFailedEvent{
		TaskID: "task-1",
	})

	if len(sender.calls) != 0 {
		t.Errorf("expected 0 notifications, got %d", len(sender.calls))
	}
}
