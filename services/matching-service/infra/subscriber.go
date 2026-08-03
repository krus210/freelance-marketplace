package infra

import (
	"encoding/json"
	"log"

	"github.com/nats-io/nats.go"
	"github.com/sskorolev/freelance-marketplace/services/matching-service/domain"
)

const (
	natsSubjectTaskCreated  = "task.created"
	natsSubjectTaskRejected = "task.rejected"
)

type natsTaskCreatedPayload struct {
	TaskID      string `json:"task_id"`
	Description string `json:"description"`
	ClientID    string `json:"client_id"`
	City        string `json:"city"`
}

type natsTaskRejectedPayload struct {
	TaskID            string `json:"task_id"`
	WorkerID          string `json:"worker_id"`
	ReassignmentCount int32  `json:"reassignment_count"`
	Description       string `json:"description"`
	City              string `json:"city"`
	ClientID          string `json:"client_id"`
}

type TaskCreatedHandler interface {
	ProcessTaskCreated(taskID, description, city, clientID string)
}

type TaskRejectedHandler interface {
	ProcessTaskRejected(taskID, workerID, city, clientID string, reassignmentCount int32)
}

type NATSSubscriber struct {
	nc *nats.Conn
}

func NewNATSSubscriber(nc *nats.Conn) *NATSSubscriber {
	return &NATSSubscriber{nc: nc}
}

func (s *NATSSubscriber) SubscribeTaskCreated(handler TaskCreatedHandler) error {
	_, err := s.nc.Subscribe(natsSubjectTaskCreated, func(msg *nats.Msg) {
		var payload natsTaskCreatedPayload
		if err := json.Unmarshal(msg.Data, &payload); err != nil {
			log.Printf("failed to unmarshal task.created: %v", err)
			return
		}
		handler.ProcessTaskCreated(payload.TaskID, payload.Description, payload.City, payload.ClientID)
	})
	if err != nil {
		return err
	}
	log.Printf("subscribed to NATS subject %s", natsSubjectTaskCreated)
	return nil
}

func (s *NATSSubscriber) SubscribeTaskRejected(handler TaskRejectedHandler) error {
	_, err := s.nc.Subscribe(natsSubjectTaskRejected, func(msg *nats.Msg) {
		var payload natsTaskRejectedPayload
		if err := json.Unmarshal(msg.Data, &payload); err != nil {
			log.Printf("failed to unmarshal task.rejected: %v", err)
			return
		}
		handler.ProcessTaskRejected(payload.TaskID, payload.WorkerID, payload.City, payload.ClientID, payload.ReassignmentCount)
	})
	if err != nil {
		return err
	}
	log.Printf("subscribed to NATS subject %s", natsSubjectTaskRejected)
	return nil
}

func ParseMatchFoundEvent(data []byte) (domain.MatchFoundEvent, error) {
	var raw struct {
		TaskID     string `json:"task_id"`
		WorkerID   string `json:"worker_id"`
		WorkerName string `json:"worker_name"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return domain.MatchFoundEvent{}, err
	}
	return domain.MatchFoundEvent{
		TaskID:     raw.TaskID,
		WorkerID:   raw.WorkerID,
		WorkerName: raw.WorkerName,
	}, nil
}
