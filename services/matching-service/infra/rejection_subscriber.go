package infra

import (
	"encoding/json"
	"log"

	"github.com/nats-io/nats.go"
	"github.com/sskorolev/freelance-marketplace/services/matching-service/domain"
	"github.com/sskorolev/freelance-marketplace/services/matching-service/usecase"
)

const natsSubjectOfferRejected = "offer.rejected"

type natsOfferRejectedPayload struct {
	TaskID   string `json:"task_id"`
	WorkerID string `json:"worker_id"`
	Reason   string `json:"reason"`
}

type OfferRejectedHandler interface {
	ProcessRejection(taskID, workerID string) (*usecase.RejectionResult, error)
	PublishReassigned(taskID, newWorkerID, newWorkerName, clientID string, reassignmentCount int32)
}

type RejectionSubscriber struct {
	nc *nats.Conn
}

func NewRejectionSubscriber(nc *nats.Conn) *RejectionSubscriber {
	return &RejectionSubscriber{nc: nc}
}

func (s *RejectionSubscriber) SubscribeOfferRejected(handler OfferRejectedHandler) error {
	_, err := s.nc.Subscribe(natsSubjectOfferRejected, func(msg *nats.Msg) {
		var payload natsOfferRejectedPayload
		if err := json.Unmarshal(msg.Data, &payload); err != nil {
			log.Printf("failed to unmarshal offer.rejected: %v", err)
			return
		}
		result, err := handler.ProcessRejection(payload.TaskID, payload.WorkerID)
		if err != nil {
			log.Printf("failed to process rejection for task %s: %v", payload.TaskID, err)
			return
		}
		if result == nil {
			log.Printf("no next candidate for task %s after rejecting worker %s", payload.TaskID, payload.WorkerID)
			return
		}
		if result.LimitReached {
			log.Printf("task %s reached max reassignment count, not reassigning", payload.TaskID)
			return
		}
		if result.Candidate != nil {
			handler.PublishReassigned(payload.TaskID, result.Candidate.WorkerID, result.Candidate.Name, result.ClientID, result.Count)
		}
	})
	if err != nil {
		return err
	}
	log.Printf("subscribed to NATS subject %s", natsSubjectOfferRejected)
	return nil
}

func ParseOfferRejectedEvent(data []byte) (domain.OfferRejectedEvent, error) {
	var raw natsOfferRejectedPayload
	if err := json.Unmarshal(data, &raw); err != nil {
		return domain.OfferRejectedEvent{}, err
	}
	return domain.OfferRejectedEvent{
		TaskID:   raw.TaskID,
		WorkerID: raw.WorkerID,
		Reason:   raw.Reason,
	}, nil
}
