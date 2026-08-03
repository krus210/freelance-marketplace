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

type Sender interface {
	Send(notifType, recipientID, title string) (string, bool)
}

type defaultSender struct {
	ids IDGenerator
}

func (s *defaultSender) Send(notifType, recipientID, title string) (string, bool) {
	notifID := s.ids.NextID()
	log.Printf("SendNotification: type=%s, recipient=%s, title=%s", notifType, recipientID, title)
	return notifID, true
}

type NotificationUseCase struct {
	ids    IDGenerator
	dedup  DedupStore
	sender Sender
}

func NewNotificationUseCase(ids IDGenerator, dedup DedupStore) *NotificationUseCase {
	uc := &NotificationUseCase{ids: ids, dedup: dedup}
	uc.sender = &defaultSender{ids: ids}
	return uc
}

func (uc *NotificationUseCase) SendOffer(workerID, taskID, message string) (string, bool) {
	notifID := uc.ids.NextID()
	log.Printf("SendOffer: sending offer to worker %s for task %s (message: %s)", workerID, taskID, message)
	return notifID, true
}

func (uc *NotificationUseCase) SendNotification(notifType, recipientID, title string) (string, bool) {
	return uc.sender.Send(notifType, recipientID, title)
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

func (uc *NotificationUseCase) HandleTaskReassigned(event domain.TaskReassignedEvent) {
	if event.ClientID == "" {
		log.Printf("task.reassigned for task %s has empty client_id, dropping", event.TaskID)
		return
	}
	log.Printf("Notifying client %s: task %s reassigned to worker %s (attempt %d)",
		event.ClientID, event.TaskID, event.NewWorkerID, event.Attempt)
	uc.sender.Send("task.reassigned", event.ClientID, "task.reassigned")
}

func (uc *NotificationUseCase) HandleTaskFailed(event domain.TaskFailedEvent) {
	if event.ClientID == "" {
		log.Printf("task.failed for task %s has empty client_id, dropping", event.TaskID)
		return
	}
	log.Printf("Notifying client %s: task %s failed (reason=%s)", event.ClientID, event.TaskID, event.Reason)
	uc.sender.Send("task.failed", event.ClientID, "task.failed")
}
