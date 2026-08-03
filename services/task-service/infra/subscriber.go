package infra

import (
	"encoding/json"
	"log"

	"github.com/nats-io/nats.go"
	"github.com/sskorolev/freelance-marketplace/services/task-service/domain"
)

const natsSubjectTaskFailed = "task.failed"

type TaskFailedHandler interface {
	HandleTaskFailed(event domain.TaskFailedEvent) error
}

type NATSSubscriber struct {
	nc *nats.Conn
}

func NewNATSSubscriber(nc *nats.Conn) *NATSSubscriber {
	return &NATSSubscriber{nc: nc}
}

func (s *NATSSubscriber) SubscribeTaskFailed(handler TaskFailedHandler) error {
	_, err := s.nc.Subscribe(natsSubjectTaskFailed, func(msg *nats.Msg) {
		var payload struct {
			TaskID   string `json:"task_id"`
			ClientID string `json:"client_id"`
			Reason   string `json:"reason"`
		}
		if err := json.Unmarshal(msg.Data, &payload); err != nil {
			log.Printf("failed to unmarshal task.failed: %v", err)
			return
		}
		if err := handler.HandleTaskFailed(domain.TaskFailedEvent{
			TaskID:   payload.TaskID,
			ClientID: payload.ClientID,
			Reason:   payload.Reason,
		}); err != nil {
			log.Printf("HandleTaskFailed returned error: %v", err)
		}
	})
	if err != nil {
		return err
	}
	log.Printf("subscribed to NATS subject %s", natsSubjectTaskFailed)
	return nil
}
