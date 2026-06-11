package usecase

import (
	"errors"
	"log"

	"github.com/sskorolev/freelance-marketplace/services/notification-service/domain"
)

var (
	ErrMissingClientID  = errors.New("client_id is required")
	ErrMissingMatchID   = errors.New("match_id is required")
)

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
	if event.ClientID == "" {
		return ErrMissingClientID
	}
	if event.MatchID == "" {
		return ErrMissingMatchID
	}

	if !uc.dedup.MarkProcessed(event.MatchID) {
		log.Printf("duplicate match.found for match %s, skipping", event.MatchID)
		return nil
	}

	log.Printf("Sending offer to worker %s for task %s (attempt %d, client %s)",
		event.WorkerID, event.TaskID, event.Attempt, event.ClientID)
	return nil
}

func (uc *NotificationUseCase) HandleTaskFailed(event domain.TaskFailedEvent) error {
	if event.ClientID == "" {
		return ErrMissingClientID
	}

	if uc.failedStore.IsTaskFailed(event.TaskID) {
		log.Printf("duplicate task.failed for task %s, skipping", event.TaskID)
		return nil
	}
	uc.failedStore.MarkTaskFailed(event.TaskID)

	log.Printf("Notifying client %s: task %s failed (%s)", event.ClientID, event.TaskID, event.Reason)
	return nil
}
