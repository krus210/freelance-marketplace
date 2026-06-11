package usecase

import (
	"errors"
	"log"

	"github.com/sskorolev/freelance-marketplace/services/notification-service/domain"
)

var ErrMissingMatchID = errors.New("match_id is required")

type IDGenerator interface {
	NextID() string
}

type DedupStore interface {
	MarkProcessed(dedupKey string) bool
}

type TaskFailedStore interface {
	IsTaskFailed(taskID string) bool
	MarkTaskFailed(taskID string)
}

type NotificationUseCase struct {
	ids         IDGenerator
	dedup       DedupStore
	failedStore TaskFailedStore
}

func NewNotificationUseCase(ids IDGenerator, dedup DedupStore, failedStore TaskFailedStore) *NotificationUseCase {
	return &NotificationUseCase{ids: ids, dedup: dedup, failedStore: failedStore}
}

func (uc *NotificationUseCase) SendOffer(workerID, taskID, message string) (string, bool) {
	notifID := uc.ids.NextID()
	log.Printf("SendOffer: sending offer to worker %s for task %s (message: %s)", workerID, taskID, message)
	return notifID, true
}

func (uc *NotificationUseCase) SendNotification(notifType, recipientID, title string) (string, bool) {
	notifID := uc.ids.NextID()
	log.Printf("SendNotification: type=%s, recipient=%s, title=%s", notifType, recipientID, title)
	return notifID, true
}

func (uc *NotificationUseCase) HandleMatchFound(event domain.MatchFoundEvent) error {
	if event.MatchID == "" {
		return ErrMissingMatchID
	}

	if !uc.dedup.MarkProcessed(event.MatchID) {
		log.Printf("duplicate match.found for match %s, skipping", event.MatchID)
		return nil
	}

	// Send worker offer (always).
	log.Printf("Sending offer to worker %s for task %s (attempt %d)",
		event.WorkerID, event.TaskID, event.Attempt)

	// Send client reassignment notification when attempt > 0 and client_id is known.
	if event.Attempt > 0 && event.ClientID != "" {
		log.Printf("Notifying client %s: task %s was reassigned (attempt %d)",
			event.ClientID, event.TaskID, event.Attempt)
	} else if event.ClientID == "" {
		log.Printf("WARNING: match.found for task %s has no client_id; skipping client notification", event.TaskID)
	}

	return nil
}

func (uc *NotificationUseCase) HandleTaskFailed(event domain.TaskFailedEvent) error {
	if event.ClientID == "" {
		return errors.New("client_id is required")
	}

	if uc.failedStore.IsTaskFailed(event.TaskID) {
		log.Printf("duplicate task.failed for task %s, skipping", event.TaskID)
		return nil
	}
	uc.failedStore.MarkTaskFailed(event.TaskID)

	log.Printf("Notifying client %s: task %s failed (%s)", event.ClientID, event.TaskID, event.Reason)
	return nil
}
