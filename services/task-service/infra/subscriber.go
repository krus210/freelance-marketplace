package infra

import (
	"encoding/json"
	"log"

	"github.com/nats-io/nats.go"
)

const (
	natsSubjectOfferRejected = "offer.rejected"
	natsSubjectMatchNotFound = "match.not_found"
)

type natsOfferRejectedPayload struct {
	TaskID   string `json:"task_id"`
	WorkerID string `json:"worker_id"`
}

type natsMatchNotFoundPayload struct {
	TaskID string `json:"task_id"`
	Reason string `json:"reason"`
}

type OfferRejectedHandler interface {
	HandleOfferRejected(taskID, workerID string)
}

type MatchNotFoundHandler interface {
	HandleMatchNotFound(taskID string)
}

type NATSSubscriber struct {
	nc *nats.Conn
}

func NewNATSSubscriber(nc *nats.Conn) *NATSSubscriber {
	return &NATSSubscriber{nc: nc}
}

func (s *NATSSubscriber) SubscribeOfferRejected(handler OfferRejectedHandler) error {
	_, err := s.nc.Subscribe(natsSubjectOfferRejected, func(msg *nats.Msg) {
		var payload natsOfferRejectedPayload
		if err := json.Unmarshal(msg.Data, &payload); err != nil {
			log.Printf("failed to unmarshal offer.rejected: %v", err)
			return
		}
		handler.HandleOfferRejected(payload.TaskID, payload.WorkerID)
	})
	if err != nil {
		return err
	}
	log.Printf("subscribed to NATS subject %s", natsSubjectOfferRejected)
	return nil
}

func (s *NATSSubscriber) SubscribeMatchNotFound(handler MatchNotFoundHandler) error {
	_, err := s.nc.Subscribe(natsSubjectMatchNotFound, func(msg *nats.Msg) {
		var payload natsMatchNotFoundPayload
		if err := json.Unmarshal(msg.Data, &payload); err != nil {
			log.Printf("failed to unmarshal match.not_found: %v", err)
			return
		}
		handler.HandleMatchNotFound(payload.TaskID)
	})
	if err != nil {
		return err
	}
	log.Printf("subscribed to NATS subject %s", natsSubjectMatchNotFound)
	return nil
}
