package usecase

import (
	"log"

	"github.com/sskorolev/freelance-marketplace/services/notification-service/domain"
)

type IDGenerator interface {
	NextID() string
}

type DedupStore interface {
	MarkProcessed(dedupKey string) bool
}

type EventPublisher interface {
	Publish(subject string, payload []byte) error
}

type NotificationUseCase struct {
	ids      IDGenerator
	dedup    DedupStore
	publisher EventPublisher
}

func NewNotificationUseCase(ids IDGenerator, dedup DedupStore) *NotificationUseCase {
	return &NotificationUseCase{ids: ids, dedup: dedup}
}

func NewNotificationUseCaseWithPublisher(ids IDGenerator, dedup DedupStore, publisher EventPublisher) *NotificationUseCase {
	return &NotificationUseCase{ids: ids, dedup: dedup, publisher: publisher}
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

	log.Printf("Sending offer to worker %s for task %s", event.WorkerID, event.TaskID)
}

func (uc *NotificationUseCase) RejectOffer(workerID, taskID, reason string) (string, bool) {
	if workerID == "" || taskID == "" {
		return "", false
	}

	notifID := uc.ids.NextID()

	if uc.publisher != nil {
		payload := []byte(`{"task_id":"` + taskID + `","worker_id":"` + workerID + `","reason":"` + reason + `"}`)
		if err := uc.publisher.Publish("offer.rejected", payload); err != nil {
			log.Printf("failed to publish offer.rejected: %v", err)
			return notifID, false
		}
	}

	log.Printf("RejectOffer: worker %s rejected task %s (reason: %s)", workerID, taskID, reason)
	return notifID, true
}

func (uc *NotificationUseCase) SendClientNotification(clientID, notifType, title, body string) (string, bool) {
	if clientID == "" {
		return "", false
	}
	notifID := uc.ids.NextID()
	log.Printf("SendClientNotification: type=%s, client=%s, title=%s, body=%s", notifType, clientID, title, body)
	return notifID, true
}

func (uc *NotificationUseCase) HandleTaskReassigned(event domain.TaskReassignedEvent) {
	dedupKey := event.TaskID + ":" + event.NewWorkerID
	if !uc.dedup.MarkProcessed(dedupKey) {
		log.Printf("duplicate task.reassigned for %s, skipping", dedupKey)
		return
	}

	title := "Task Reassigned"
	body := "Your task is being matched to another freelancer. Attempt " + itoa(event.ReassignmentCount) + " of 3."
	uc.SendClientNotification(event.ClientID, "reassignment", title, body)
}

func (uc *NotificationUseCase) HandleTaskMatchFailed(event domain.TaskMatchFailedEvent) {
	dedupKey := event.TaskID + ":failed"
	if !uc.dedup.MarkProcessed(dedupKey) {
		log.Printf("duplicate task.match_failed for %s, skipping", dedupKey)
		return
	}

	title := "No Freelancer Found"
	body := "No suitable freelancer was found for your task after 3 attempts."
	uc.SendClientNotification(event.ClientID, "match_failed", title, body)
}

func itoa(n int32) string {
	if n == 0 {
		return "0"
	}
	var digits []byte
	for n > 0 {
		digits = append([]byte{byte('0' + n%10)}, digits...)
		n /= 10
	}
	return string(digits)
}
