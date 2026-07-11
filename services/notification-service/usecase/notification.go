package usecase

import (
	"encoding/json"
	"log"

	"github.com/sskorolev/freelance-marketplace/services/notification-service/domain"
)

const (
	natsSubjectOfferRejected = "offer.rejected"
)

type IDGenerator interface {
	NextID() string
}

type DedupStore interface {
	MarkProcessed(dedupKey string) bool
}

type RejectionDedupStore interface {
	MarkRejectionProcessed(workerID, taskID string) bool
}

type NATSPublisher interface {
	Publish(subject string, payload []byte) error
}

type NotificationUseCase struct {
	ids      IDGenerator
	dedup    DedupStore
	rejDedup RejectionDedupStore
	pub      NATSPublisher
}

func NewNotificationUseCase(ids IDGenerator, dedup DedupStore, pub NATSPublisher) *NotificationUseCase {
	rejDedup, _ := dedup.(RejectionDedupStore)
	return &NotificationUseCase{ids: ids, dedup: dedup, rejDedup: rejDedup, pub: pub}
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

func (uc *NotificationUseCase) HandleMatchFound(event domain.MatchFoundEvent) {
	dedupKey := event.MatchID
	if dedupKey == "" {
		dedupKey = event.TaskID
	}

	if !uc.dedup.MarkProcessed(dedupKey) {
		log.Printf("duplicate match.found for %s, skipping", dedupKey)
		return
	}

	if event.ReassignmentCount > 0 && event.ClientID != "" {
		uc.SendNotification("reassignment", event.ClientID,
			"Task reassigned: worker declined, offering to next freelancer")
		log.Printf("sent reassignment notification to client %s for task %s", event.ClientID, event.TaskID)
	}

	log.Printf("Sending offer to worker %s for task %s", event.WorkerID, event.TaskID)
}

func (uc *NotificationUseCase) RejectOffer(workerID, taskID, reason string) bool {
	if uc.rejDedup != nil && !uc.rejDedup.MarkRejectionProcessed(workerID, taskID) {
		log.Printf("duplicate rejection for worker %s task %s, skipping", workerID, taskID)
		return true
	}

	payload, err := json.Marshal(struct {
		TaskID   string `json:"task_id"`
		WorkerID string `json:"worker_id"`
		Reason   string `json:"reason"`
	}{
		TaskID:   taskID,
		WorkerID: workerID,
		Reason:   reason,
	})
	if err != nil {
		log.Printf("failed to marshal offer.rejected: %v", err)
		return false
	}

	if uc.pub != nil {
		if err := uc.pub.Publish(natsSubjectOfferRejected, payload); err != nil {
			log.Printf("failed to publish offer.rejected: %v", err)
			return false
		}
	}

	log.Printf("published offer.rejected for task %s worker %s", taskID, workerID)
	return true
}

func (uc *NotificationUseCase) HandleTaskFailed(event domain.TaskFailedEvent) {
	if event.ClientID != "" {
		uc.SendNotification("task_failed", event.ClientID,
			"All available workers have declined your task. The task has been marked as failed.")
		log.Printf("sent task_failed notification to client %s for task %s", event.ClientID, event.TaskID)
	}
}
