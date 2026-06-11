package infra

import (
	"encoding/json"
	"log"

	"github.com/nats-io/nats.go"
)

const (
	natsSubjectTaskCreated   = "task.created"
	natsSubjectOfferDeclined = "offer.declined"
)

type taskCreatedPayload struct {
	TaskID      string `json:"task_id"`
	Description string `json:"description"`
	ClientID    string `json:"client_id"`
	City        string `json:"city"`
	CityID      string `json:"city_id"`
}

type offerDeclinedPayload struct {
	TaskID     string `json:"task_id"`
	ClientID   string `json:"client_id"`
	TaskCityID string `json:"task_city_id"`
	Attempt    int32  `json:"attempt"`
}

type TaskCreatedHandler interface {
	ProcessTaskCreated(taskID, description, city, cityID, clientID string)
}

type OfferDeclinedHandler interface {
	ProcessOfferDeclined(taskID, clientID, taskCityID string, attempt int32)
}

type NATSSubscriber struct {
	nc *nats.Conn
}

func NewNATSSubscriber(nc *nats.Conn) *NATSSubscriber {
	return &NATSSubscriber{nc: nc}
}

func (s *NATSSubscriber) SubscribeTaskCreated(handler TaskCreatedHandler) error {
	_, err := s.nc.Subscribe(natsSubjectTaskCreated, func(msg *nats.Msg) {
		var payload taskCreatedPayload
		if err := json.Unmarshal(msg.Data, &payload); err != nil {
			log.Printf("failed to unmarshal task.created: %v", err)
			return
		}
		handler.ProcessTaskCreated(payload.TaskID, payload.Description, payload.City, payload.CityID, payload.ClientID)
	})
	if err != nil {
		return err
	}
	log.Printf("subscribed to NATS subject %s", natsSubjectTaskCreated)
	return nil
}

func (s *NATSSubscriber) SubscribeOfferDeclined(handler OfferDeclinedHandler) error {
	_, err := s.nc.Subscribe(natsSubjectOfferDeclined, func(msg *nats.Msg) {
		var payload offerDeclinedPayload
		if err := json.Unmarshal(msg.Data, &payload); err != nil {
			log.Printf("failed to unmarshal offer.declined: %v", err)
			return
		}
		handler.ProcessOfferDeclined(payload.TaskID, payload.ClientID, payload.TaskCityID, payload.Attempt)
	})
	if err != nil {
		return err
	}
	log.Printf("subscribed to NATS subject %s", natsSubjectOfferDeclined)
	return nil
}

func ParseMatchFoundEvent(data []byte) (taskID, workerID, workerName, matchID, clientID string, attempt int32, err error) {
	var raw struct {
		TaskID     string `json:"task_id"`
		WorkerID   string `json:"worker_id"`
		WorkerName string `json:"worker_name"`
		MatchID    string `json:"match_id"`
		ClientID   string `json:"client_id"`
		Attempt    int32  `json:"attempt"`
	}
	if err = json.Unmarshal(data, &raw); err != nil {
		return
	}
	return raw.TaskID, raw.WorkerID, raw.WorkerName, raw.MatchID, raw.ClientID, raw.Attempt, nil
}
