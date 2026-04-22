package infra

import (
	"encoding/json"
	"log"

	"github.com/nats-io/nats.go"
	"github.com/sskorolev/freelance-marketplace/services/matching-service/domain"
)

const natsSubjectTaskCreated = "task.created"

const natsSubjectOfferDeclined = "offer.declined"

type natsOfferDeclinedPayload struct {
	TaskID   string `json:"task_id"`
	WorkerID string `json:"worker_id"`
}

type OfferDeclinedHandler interface {
	ProcessOfferDeclined(taskID, workerID string)
}

type natsTaskCreatedPayload struct {
	TaskID      string `json:"task_id"`
	Description string `json:"description"`
	ClientID    string `json:"client_id"`
	City        string `json:"city"`
}

type TaskCreatedHandler interface {
	ProcessTaskCreated(taskID, description, city string)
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
		handler.ProcessTaskCreated(payload.TaskID, payload.Description, payload.City)
	})
	if err != nil {
		return err
	}
	log.Printf("subscribed to NATS subject %s", natsSubjectTaskCreated)
	return nil
}

func (s *NATSSubscriber) SubscribeOfferDeclined(handler OfferDeclinedHandler) error {
	_, err := s.nc.Subscribe(natsSubjectOfferDeclined, func(msg *nats.Msg) {
		var payload natsOfferDeclinedPayload
		if err := json.Unmarshal(msg.Data, &payload); err != nil {
			log.Printf("failed to unmarshal offer.declined: %v", err)
			return
		}
		handler.ProcessOfferDeclined(payload.TaskID, payload.WorkerID)
	})
	if err != nil {
		return err
	}
	log.Printf("subscribed to NATS subject %s", natsSubjectOfferDeclined)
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
