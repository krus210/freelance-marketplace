package infra

import (
	"encoding/json"
	"log"

	"github.com/nats-io/nats.go"
	"github.com/sskorolev/freelance-marketplace/services/notification-service/domain"
)

const natsSubjectMatchFound = "match.found"

type natsMatchFoundPayload struct {
	TaskID            string `json:"task_id"`
	WorkerID          string `json:"worker_id"`
	WorkerName        string `json:"worker_name"`
	MatchID           string `json:"match_id"`
	ReassignmentCount int32  `json:"reassignment_count"`
	ClientID          string `json:"client_id"`
}

type MatchFoundHandler interface {
	HandleMatchFound(event domain.MatchFoundEvent)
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
			TaskID:            payload.TaskID,
			WorkerID:          payload.WorkerID,
			WorkerName:        payload.WorkerName,
			MatchID:           payload.MatchID,
			ReassignmentCount: payload.ReassignmentCount,
			ClientID:          payload.ClientID,
		})
	})
	if err != nil {
		return err
	}
	log.Printf("subscribed to NATS subject %s", natsSubjectMatchFound)
	return nil
}
