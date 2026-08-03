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

type NotificationUseCase struct {
	ids   IDGenerator
	dedup DedupStore
}

func NewNotificationUseCase(ids IDGenerator, dedup DedupStore) *NotificationUseCase {
	return &NotificationUseCase{ids: ids, dedup: dedup}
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

func (uc *NotificationUseCase) HandleTaskReassigned(taskID, clientID, newWorkerName string) {
	dedupKey := "task_reassigned:" + taskID + ":" + newWorkerName
	if !uc.dedup.MarkProcessed(dedupKey) {
		log.Printf("duplicate task.reassigned for task %s worker %s, skipping", taskID, newWorkerName)
		return
	}
	uc.SendNotification("task_reassigned", clientID, "Task reassigned to "+newWorkerName)
}

func (uc *NotificationUseCase) HandleTaskFailed(taskID, clientID string) {
	dedupKey := "task_failed:" + taskID
	if !uc.dedup.MarkProcessed(dedupKey) {
		log.Printf("duplicate task.failed for task %s, skipping", taskID)
		return
	}
	uc.SendNotification("task_failed", clientID, "Task could not be assigned")
}
