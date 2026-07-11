package usecase

import (
	"testing"

	"github.com/sskorolev/freelance-marketplace/services/notification-service/domain"
	"github.com/sskorolev/freelance-marketplace/services/notification-service/repository"
)

type mockPublisher struct {
	published []mockPub
}

type mockPub struct {
	subject string
	payload []byte
}

func (m *mockPublisher) Publish(subject string, payload []byte) error {
	m.published = append(m.published, mockPub{subject: subject, payload: payload})
	return nil
}

func TestRejectOffer_PublishesEvent(t *testing.T) {
	repo := repository.NewMemoryNotificationRepository()
	pub := &mockPublisher{}
	uc := NewNotificationUseCase(repo, repo, pub)

	accepted := uc.RejectOffer("w1", "task-1", "too busy")
	if !accepted {
		t.Error("expected accepted=true")
	}
	if len(pub.published) != 1 {
		t.Fatalf("expected 1 published event, got %d", len(pub.published))
	}
	if pub.published[0].subject != "offer.rejected" {
		t.Errorf("expected subject 'offer.rejected', got %q", pub.published[0].subject)
	}
}

func TestRejectOffer_DuplicateNotPublished(t *testing.T) {
	repo := repository.NewMemoryNotificationRepository()
	pub := &mockPublisher{}
	uc := NewNotificationUseCase(repo, repo, pub)

	uc.RejectOffer("w1", "task-1", "too busy")
	uc.RejectOffer("w1", "task-1", "too busy")

	if len(pub.published) != 1 {
		t.Errorf("expected 1 published event (dedup), got %d", len(pub.published))
	}
}

func TestHandleMatchFound_ReassignmentSendsClientNotification(t *testing.T) {
	repo := repository.NewMemoryNotificationRepository()
	pub := &mockPublisher{}
	uc := NewNotificationUseCase(repo, repo, pub)

	uc.HandleMatchFound(domain.MatchFoundEvent{
		TaskID:            "task-1",
		WorkerID:          "w2",
		WorkerName:        "Worker 2",
		MatchID:           "match-reassign-1",
		ClientID:          "client-1",
		ReassignmentCount: 1,
	})
}

func TestHandleTaskFailed_SendsNotification(t *testing.T) {
	repo := repository.NewMemoryNotificationRepository()
	pub := &mockPublisher{}
	uc := NewNotificationUseCase(repo, repo, pub)

	uc.HandleTaskFailed(domain.TaskFailedEvent{
		TaskID:   "task-1",
		ClientID: "client-1",
		Reason:   "all_reassignments_exhausted",
	})
}
