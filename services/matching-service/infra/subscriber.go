package infra

import (
	"encoding/json"
	"log"

	"github.com/nats-io/nats.go"
	"github.com/sskorolev/freelance-marketplace/services/matching-service/domain"
)

type natsTaskCreatedPayload struct {
	TaskID      string `json:"task_id"`
	Description string `json:"description"`
	ClientID    string `json:"client_id"`
	City        string `json:"city"`
}

type natsTaskOfferRejectedPayload struct {
	TaskID             string   `json:"task_id"`
	Description        string   `json:"description"`
	ClientID           string   `json:"client_id"`
	City               string   `json:"city"`
	RejectedWorkerID   string   `json:"rejected_worker_id"`
	ReassignmentCount  int32    `json:"reassignment_count"`
	AttemptedWorkerIDs []string `json:"attempted_worker_ids"`
}

type TaskCreatedHandler interface {
	ProcessTaskCreated(taskID, description, clientID, city string)
}

type TaskOfferRejectedHandler interface {
	ProcessTaskOfferRejected(event domain.TaskOfferRejectedEvent)
}

type NATSSubscriber struct {
	nc *nats.Conn
}

func NewNATSSubscriber(nc *nats.Conn) *NATSSubscriber {
	return &NATSSubscriber{nc: nc}
}

func (s *NATSSubscriber) SubscribeTaskCreated(handler TaskCreatedHandler) error {
	_, err := s.nc.Subscribe(domain.TaskCreatedSubject, func(msg *nats.Msg) {
		var payload natsTaskCreatedPayload
		if err := json.Unmarshal(msg.Data, &payload); err != nil {
			log.Printf("failed to unmarshal %s: %v", domain.TaskCreatedSubject, err)
			return
		}
		handler.ProcessTaskCreated(payload.TaskID, payload.Description, payload.ClientID, payload.City)
	})
	if err != nil {
		return err
	}
	log.Printf("subscribed to NATS subject %s", domain.TaskCreatedSubject)
	return nil
}

func (s *NATSSubscriber) SubscribeTaskOfferRejected(handler TaskOfferRejectedHandler) error {
	_, err := s.nc.Subscribe(domain.TaskOfferRejectedSubject, func(msg *nats.Msg) {
		var payload natsTaskOfferRejectedPayload
		if err := json.Unmarshal(msg.Data, &payload); err != nil {
			log.Printf("failed to unmarshal %s: %v", domain.TaskOfferRejectedSubject, err)
			return
		}
		handler.ProcessTaskOfferRejected(domain.TaskOfferRejectedEvent{
			TaskID:             payload.TaskID,
			Description:        payload.Description,
			ClientID:           payload.ClientID,
			City:               payload.City,
			RejectedWorkerID:   payload.RejectedWorkerID,
			ReassignmentCount:  payload.ReassignmentCount,
			AttemptedWorkerIDs: payload.AttemptedWorkerIDs,
		})
	})
	if err != nil {
		return err
	}
	log.Printf("subscribed to NATS subject %s", domain.TaskOfferRejectedSubject)
	return nil
}
