package infra

import (
	"encoding/json"
	"log"

	"github.com/nats-io/nats.go"
	"github.com/sskorolev/freelance-marketplace/services/notification-service/domain"
)

const (
	natsSubjectMatchFound = "match.found"
	natsSubjectTaskFailed = "task.failed"
)

type natsMatchFoundPayload struct {
	TaskID     string `json:"task_id"`
	WorkerID   string `json:"worker_id"`
	WorkerName string `json:"worker_name"`
	MatchID    string `json:"match_id"`
	ClientID   string `json:"client_id"`
	Attempt    int32  `json:"attempt"`
}

type natsTaskFailedPayload struct {
	TaskID   string `json:"task_id"`
	ClientID string `json:"client_id"`
	Reason   string `json:"reason"`
}

type MatchFoundHandler interface {
	HandleMatchFound(event domain.MatchFoundEvent) error
}

type TaskFailedHandler interface {
	HandleTaskFailed(event domain.TaskFailedEvent) error
}

type NATSSubscriber struct {
	nc *nats.Conn
}

func NewNATSSubscriber(nc *nats.Conn) *NATSSubscriber {
	return &NATSSubscriber{nc: nc}
}

func (s *NATSSubscriber) SubscribeMatchFound(handler MatchFoundHandler) error {
	_, err := s.nc.Subscribe(natsSubjectMatchFound, func(msg *nats.Msg) {
		var payload natsMatchFoundPayload
		if err := json.Unmarshal(msg.Data, &payload); err != nil {
			log.Printf("failed to unmarshal match.found: %v", err)
			return
		}
		if err := handler.HandleMatchFound(domain.MatchFoundEvent{
			TaskID:     payload.TaskID,
			WorkerID:   payload.WorkerID,
			WorkerName: payload.WorkerName,
			MatchID:    payload.MatchID,
			ClientID:   payload.ClientID,
			Attempt:    payload.Attempt,
		}); err != nil {
			log.Printf("HandleMatchFound error: %v", err)
		}
	})
	if err != nil {
		return err
	}
	log.Printf("subscribed to NATS subject %s", natsSubjectMatchFound)
	return nil
}

func (s *NATSSubscriber) SubscribeTaskFailed(handler TaskFailedHandler) error {
	_, err := s.nc.Subscribe(natsSubjectTaskFailed, func(msg *nats.Msg) {
		var payload natsTaskFailedPayload
		if err := json.Unmarshal(msg.Data, &payload); err != nil {
			log.Printf("failed to unmarshal task.failed: %v", err)
			return
		}
		if err := handler.HandleTaskFailed(domain.TaskFailedEvent{
			TaskID:   payload.TaskID,
			ClientID: payload.ClientID,
			Reason:   payload.Reason,
		}); err != nil {
			log.Printf("HandleTaskFailed error: %v", err)
		}
	})
	if err != nil {
		return err
	}
	log.Printf("subscribed to NATS subject %s", natsSubjectTaskFailed)
	return nil
}
