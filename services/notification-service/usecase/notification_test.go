package usecase

import (
	"bytes"
	"log"
	"strings"
	"testing"

	"github.com/sskorolev/freelance-marketplace/services/notification-service/domain"
	"github.com/sskorolev/freelance-marketplace/services/notification-service/repository"
)

func TestHandleMatchFoundNotifiesClientOnlyForReassignments(t *testing.T) {
	repo := repository.NewMemoryNotificationRepository()
	uc := NewNotificationUseCase(repo, repo)

	var buf bytes.Buffer
	prevWriter := log.Writer()
	log.SetOutput(&buf)
	defer log.SetOutput(prevWriter)

	uc.HandleMatchFound(domain.MatchFoundEvent{
		TaskID:            "task-1",
		WorkerID:          "worker-1",
		MatchID:           "match-1",
		ClientID:          "client-1",
		ReassignmentCount: 0,
	})
	if strings.Contains(buf.String(), reassignmentNotificationType) {
		t.Fatalf("unexpected reassignment notification for initial match: %s", buf.String())
	}

	buf.Reset()
	uc.HandleMatchFound(domain.MatchFoundEvent{
		TaskID:            "task-1",
		WorkerID:          "worker-2",
		MatchID:           "match-2",
		ClientID:          "client-1",
		ReassignmentCount: 1,
	})
	if !strings.Contains(buf.String(), reassignmentNotificationType) {
		t.Fatalf("expected reassignment notification log, got: %s", buf.String())
	}
}

func TestHandleTaskReassignmentFailedNotifiesClient(t *testing.T) {
	repo := repository.NewMemoryNotificationRepository()
	uc := NewNotificationUseCase(repo, repo)

	var buf bytes.Buffer
	prevWriter := log.Writer()
	log.SetOutput(&buf)
	defer log.SetOutput(prevWriter)

	uc.HandleTaskReassignmentFailed(domain.TaskReassignmentFailedEvent{
		TaskID:            "task-9",
		ClientID:          "client-9",
		ReassignmentCount: 3,
	})
	if !strings.Contains(buf.String(), reassignmentFailedType) {
		t.Fatalf("expected failure notification log, got: %s", buf.String())
	}
}
