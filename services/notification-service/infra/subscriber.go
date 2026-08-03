package infra

import (
	"encoding/json"
	"log"

	"github.com/nats-io/nats.go"
	"github.com/sskorolev/freelance-marketplace/services/notification-service/domain"
)

const (
	natsSubjectMatchFound   = "match.found"
	natsSubjectTaskRejected = "task.rejected"
	natsSubjectTaskFailed   = "task.failed"
)

type natsMatchFoundPayload struct {
	TaskID     string `json:"task_id"`
	WorkerID   string `json:"worker_id"`
	WorkerName string `json:"worker_name"`
	MatchID    string `json:"match_id"`
}

type natsTaskRejectedPayload struct {
	TaskID            string `json:"task_id"`
	ClientID          string `json:"client_id"`
	ReassignmentCount int32  `json:"reassignment_count"`
}

type natsTaskFailedPayload struct {
	TaskID   string `json:"task_id"`
	ClientID string `json:"client_id"`
	Reason   string `json:"reason"`
}

type MatchFoundHandler interface {
	HandleMatchFound(event domain.MatchFoundEvent)
}

type TaskRejectedHandler interface {
	HandleTaskRejected(event domain.TaskRejectedEvent)
}

type TaskFailedHandler interface {
	HandleTaskFailed(event domain.TaskFailedEvent)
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
		handler.HandleMatchFound(domain.MatchFoundEvent{
			TaskID:     payload.TaskID,
			WorkerID:   payload.WorkerID,
			WorkerName: payload.WorkerName,
			MatchID:    payload.MatchID,
		})
	})
	if err != nil {
		return err
	}
	log.Printf("subscribed to NATS subject %s", natsSubjectMatchFound)
	return nil
}

func (s *NATSSubscriber) SubscribeTaskRejected(handler TaskRejectedHandler) error {
	_, err := s.nc.Subscribe(natsSubjectTaskRejected, func(msg *nats.Msg) {
		var payload natsTaskRejectedPayload
		if err := json.Unmarshal(msg.Data, &payload); err != nil {
			log.Printf("failed to unmarshal task.rejected: %v", err)
			return
		}
		handler.HandleTaskRejected(domain.TaskRejectedEvent{
			TaskID:            payload.TaskID,
			ClientID:          payload.ClientID,
			ReassignmentCount: payload.ReassignmentCount,
		})
	})
	if err != nil {
		return err
	}
	log.Printf("subscribed to NATS subject %s", natsSubjectTaskRejected)
	return nil
}

func (s *NATSSubscriber) SubscribeTaskFailed(handler TaskFailedHandler) error {
	_, err := s.nc.Subscribe(natsSubjectTaskFailed, func(msg *nats.Msg) {
		var payload natsTaskFailedPayload
		if err := json.Unmarshal(msg.Data, &payload); err != nil {
			log.Printf("failed to unmarshal task.failed: %v", err)
			return
		}
		handler.HandleTaskFailed(domain.TaskFailedEvent{
			TaskID:   payload.TaskID,
			ClientID: payload.ClientID,
			Reason:   payload.Reason,
		})
	})
	if err != nil {
		return err
	}
	log.Printf("subscribed to NATS subject %s", natsSubjectTaskFailed)
	return nil
}
