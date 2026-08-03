package infra

import (
	"encoding/json"
	"log"

	"github.com/nats-io/nats.go"
)

const (
	natsSubjectMatchFound  = "match.found"
	natsSubjectMatchFailed = "match.failed"
)

type natsMatchFoundPayload struct {
	TaskID   string `json:"task_id"`
	WorkerID string `json:"worker_id"`
}

type natsMatchFailedPayload struct {
	TaskID string `json:"task_id"`
}

type MatchEventsHandler interface {
	ProcessMatchFound(taskID, workerID string)
	ProcessMatchFailed(taskID string)
}

type NATSSubscriber struct {
	nc *nats.Conn
}

func NewNATSSubscriber(nc *nats.Conn) *NATSSubscriber {
	return &NATSSubscriber{nc: nc}
}

func (s *NATSSubscriber) SubscribeMatchEvents(handler MatchEventsHandler) error {
	_, err := s.nc.Subscribe(natsSubjectMatchFound, func(msg *nats.Msg) {
		var payload natsMatchFoundPayload
		if err := json.Unmarshal(msg.Data, &payload); err != nil {
			log.Printf("failed to unmarshal match.found: %v", err)
			return
		}
		handler.ProcessMatchFound(payload.TaskID, payload.WorkerID)
	})
	if err != nil {
		return err
	}
	log.Printf("subscribed to NATS subject %s", natsSubjectMatchFound)

	_, err = s.nc.Subscribe(natsSubjectMatchFailed, func(msg *nats.Msg) {
		var payload natsMatchFailedPayload
		if err := json.Unmarshal(msg.Data, &payload); err != nil {
			log.Printf("failed to unmarshal match.failed: %v", err)
			return
		}
		handler.ProcessMatchFailed(payload.TaskID)
	})
	if err != nil {
		return err
	}
	log.Printf("subscribed to NATS subject %s", natsSubjectMatchFailed)

	return nil
}
