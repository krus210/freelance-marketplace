package infra

import (
	"encoding/json"
	"log"

	"github.com/nats-io/nats.go"
	"github.com/sskorolev/freelance-marketplace/services/notification-service/domain"
)

type MatchFoundHandler interface {
	HandleMatchFound(event domain.MatchFoundEvent)
}

type TaskReassignmentFailedHandler interface {
	HandleTaskReassignmentFailed(event domain.TaskReassignmentFailedEvent)
}

type NATSSubscriber struct {
	nc *nats.Conn
}

func NewNATSSubscriber(nc *nats.Conn) *NATSSubscriber {
	return &NATSSubscriber{nc: nc}
}

func (s *NATSSubscriber) SubscribeMatchFound(handler MatchFoundHandler) error {
	_, err := s.nc.Subscribe("match.found", func(msg *nats.Msg) {
		var payload domain.MatchFoundEvent
		if err := json.Unmarshal(msg.Data, &payload); err != nil {
			log.Printf("failed to unmarshal match.found: %v", err)
			return
		}
		handler.HandleMatchFound(payload)
	})
	if err != nil {
		return err
	}
	log.Printf("subscribed to NATS subject %s", "match.found")
	return nil
}

func (s *NATSSubscriber) SubscribeTaskReassignmentFailed(handler TaskReassignmentFailedHandler) error {
	_, err := s.nc.Subscribe("task.reassignment-failed", func(msg *nats.Msg) {
		var payload domain.TaskReassignmentFailedEvent
		if err := json.Unmarshal(msg.Data, &payload); err != nil {
			log.Printf("failed to unmarshal task.reassignment-failed: %v", err)
			return
		}
		handler.HandleTaskReassignmentFailed(payload)
	})
	if err != nil {
		return err
	}
	log.Printf("subscribed to NATS subject %s", "task.reassignment-failed")
	return nil
}
