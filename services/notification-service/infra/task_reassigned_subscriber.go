package infra

import (
	"encoding/json"
	"log"

	"github.com/nats-io/nats.go"
	"github.com/sskorolev/freelance-marketplace/services/notification-service/domain"
)

const natsSubjectTaskReassigned = "task.reassigned"

type natsTaskReassignedPayload struct {
	TaskID            string `json:"task_id"`
	NewWorkerID       string `json:"new_worker_id"`
	NewWorkerName     string `json:"new_worker_name"`
	ReassignmentCount int32  `json:"reassignment_count"`
	ClientID          string `json:"client_id"`
}

type TaskReassignedHandler interface {
	HandleTaskReassigned(event domain.TaskReassignedEvent)
}

type TaskReassignedSubscriber struct {
	nc *nats.Conn
}

func NewTaskReassignedSubscriber(nc *nats.Conn) *TaskReassignedSubscriber {
	return &TaskReassignedSubscriber{nc: nc}
}

func (s *TaskReassignedSubscriber) Subscribe(handler TaskReassignedHandler) error {
	_, err := s.nc.Subscribe(natsSubjectTaskReassigned, func(msg *nats.Msg) {
		var payload natsTaskReassignedPayload
		if err := json.Unmarshal(msg.Data, &payload); err != nil {
			log.Printf("failed to unmarshal task.reassigned: %v", err)
			return
		}
		handler.HandleTaskReassigned(domain.TaskReassignedEvent{
			TaskID:            payload.TaskID,
			NewWorkerID:       payload.NewWorkerID,
			NewWorkerName:     payload.NewWorkerName,
			ReassignmentCount: payload.ReassignmentCount,
			ClientID:          payload.ClientID,
		})
	})
	if err != nil {
		return err
	}
	log.Printf("subscribed to NATS subject %s", natsSubjectTaskReassigned)
	return nil
}
