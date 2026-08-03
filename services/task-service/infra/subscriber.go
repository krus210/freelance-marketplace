package infra

import (
	"encoding/json"
	"log"

	"github.com/nats-io/nats.go"
	"github.com/sskorolev/freelance-marketplace/services/task-service/domain"
)

type MatchFoundHandler interface {
	ApplyMatchFound(event domain.MatchFoundEvent) error
}

type MatchNoneFoundHandler interface {
	ApplyMatchNoneFound(event domain.MatchNoneFoundEvent) error
}

type NATSSubscriber struct {
	nc *nats.Conn
}

func NewNATSSubscriber(nc *nats.Conn) *NATSSubscriber {
	return &NATSSubscriber{nc: nc}
}

func (s *NATSSubscriber) SubscribeMatchFound(handler MatchFoundHandler) error {
	_, err := s.nc.Subscribe(domain.MatchFoundSubject, func(msg *nats.Msg) {
		var event domain.MatchFoundEvent
		if err := json.Unmarshal(msg.Data, &event); err != nil {
			log.Printf("failed to unmarshal %s: %v", domain.MatchFoundSubject, err)
			return
		}
		if err := handler.ApplyMatchFound(event); err != nil {
			log.Printf("failed to handle %s: %v", domain.MatchFoundSubject, err)
		}
	})
	if err != nil {
		return err
	}
	log.Printf("subscribed to NATS subject %s", domain.MatchFoundSubject)
	return nil
}

func (s *NATSSubscriber) SubscribeMatchNoneFound(handler MatchNoneFoundHandler) error {
	_, err := s.nc.Subscribe(domain.MatchNoneFoundSubject, func(msg *nats.Msg) {
		var event domain.MatchNoneFoundEvent
		if err := json.Unmarshal(msg.Data, &event); err != nil {
			log.Printf("failed to unmarshal %s: %v", domain.MatchNoneFoundSubject, err)
			return
		}
		if err := handler.ApplyMatchNoneFound(event); err != nil {
			log.Printf("failed to handle %s: %v", domain.MatchNoneFoundSubject, err)
		}
	})
	if err != nil {
		return err
	}
	log.Printf("subscribed to NATS subject %s", domain.MatchNoneFoundSubject)
	return nil
}
