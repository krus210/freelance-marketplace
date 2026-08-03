package infra

import (
	"encoding/json"
	"log"

	"github.com/nats-io/nats.go"
	"github.com/sskorolev/freelance-marketplace/services/notification-service/domain"
)

const (
	natsSubjectMatchFound     = "match.found"
	natsSubjectTaskReassigned = "task.reassigned"
	natsSubjectTaskFailed     = "task.failed"
)

type natsMatchFoundPayload struct {
	TaskID     string `json:"task_id"`
	WorkerID   string `json:"worker_id"`
	WorkerName string `json:"worker_name"`
	MatchID    string `json:"match_id"`
}

type natsTaskReassignedPayload struct {
	TaskID        string `json:"task_id"`
	ClientID      string `json:"client_id"`
	NewWorkerName string `json:"new_worker_name"`
}

type natsTaskFailedPayload struct {
	TaskID   string `json:"task_id"`
	ClientID string `json:"client_id"`
}

type MatchFoundHandler interface {
	HandleMatchFound(event domain.MatchFoundEvent)
}

type TaskReassignedHandler interface {
	HandleTaskReassigned(taskID, clientID, newWorkerName string)
}

type TaskFailedHandler interface {
	HandleTaskFailed(taskID, clientID string)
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

func (s *NATSSubscriber) SubscribeTaskReassigned(handler TaskReassignedHandler) error {
	_, err := s.nc.Subscribe(natsSubjectTaskReassigned, func(msg *nats.Msg) {
		var payload natsTaskReassignedPayload
		if err := json.Unmarshal(msg.Data, &payload); err != nil {
			log.Printf("failed to unmarshal task.reassigned: %v", err)
			return
		}
		handler.HandleTaskReassigned(payload.TaskID, payload.ClientID, payload.NewWorkerName)
	})
	if err != nil {
		return err
	}
	log.Printf("subscribed to NATS subject %s", natsSubjectTaskReassigned)
	return nil
}

func (s *NATSSubscriber) SubscribeTaskFailed(handler TaskFailedHandler) error {
	_, err := s.nc.Subscribe(natsSubjectTaskFailed, func(msg *nats.Msg) {
		var payload natsTaskFailedPayload
		if err := json.Unmarshal(msg.Data, &payload); err != nil {
			log.Printf("failed to unmarshal task.failed: %v", err)
			return
		}
		handler.HandleTaskFailed(payload.TaskID, payload.ClientID)
	})
	if err != nil {
		return err
	}
	log.Printf("subscribed to NATS subject %s", natsSubjectTaskFailed)
	return nil
}
