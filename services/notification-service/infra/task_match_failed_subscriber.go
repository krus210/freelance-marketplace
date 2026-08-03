package infra

import (
	"encoding/json"
	"log"

	"github.com/nats-io/nats.go"
	"github.com/sskorolev/freelance-marketplace/services/notification-service/domain"
)

const natsSubjectTaskMatchFailed = "task.match_failed"

type natsTaskMatchFailedPayload struct {
	TaskID            string `json:"task_id"`
	ClientID          string `json:"client_id"`
	ReassignmentCount int32  `json:"reassignment_count"`
}

type TaskMatchFailedHandler interface {
	HandleTaskMatchFailed(event domain.TaskMatchFailedEvent)
}

type TaskMatchFailedSubscriber struct {
	nc *nats.Conn
}

func NewTaskMatchFailedSubscriber(nc *nats.Conn) *TaskMatchFailedSubscriber {
	return &TaskMatchFailedSubscriber{nc: nc}
}

func (s *TaskMatchFailedSubscriber) Subscribe(handler TaskMatchFailedHandler) error {
	_, err := s.nc.Subscribe(natsSubjectTaskMatchFailed, func(msg *nats.Msg) {
		var payload natsTaskMatchFailedPayload
		if err := json.Unmarshal(msg.Data, &payload); err != nil {
			log.Printf("failed to unmarshal task.match_failed: %v", err)
			return
		}
		handler.HandleTaskMatchFailed(domain.TaskMatchFailedEvent{
			TaskID:            payload.TaskID,
			ClientID:          payload.ClientID,
			ReassignmentCount: payload.ReassignmentCount,
		})
	})
	if err != nil {
		return err
	}
	log.Printf("subscribed to NATS subject %s", natsSubjectTaskMatchFailed)
	return nil
}
