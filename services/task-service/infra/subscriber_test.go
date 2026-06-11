package infra_test

import (
	"encoding/json"
	"testing"

	"github.com/sskorolev/freelance-marketplace/services/task-service/infra"
)

type fakeMatchHandler struct {
	matchFoundCalls []matchFoundCall
	exhaustedCalls  []string
}

type matchFoundCall struct{ taskID, workerID string }

func (f *fakeMatchHandler) HandleMatchFound(taskID, workerID string) error {
	f.matchFoundCalls = append(f.matchFoundCalls, matchFoundCall{taskID, workerID})
	return nil
}

func (f *fakeMatchHandler) HandleMatchExhausted(taskID string) error {
	f.exhaustedCalls = append(f.exhaustedCalls, taskID)
	return nil
}

func TestEC004_DuplicateMatchFoundIdempotent(t *testing.T) {
	handler := &fakeMatchHandler{}
	sub := infra.NewTaskEventSubscriber(handler)

	payload, _ := json.Marshal(map[string]string{
		"task_id":   "t1",
		"worker_id": "w1",
	})
	if err := sub.HandleMatchFound(payload); err != nil {
		t.Fatalf("first delivery error: %v", err)
	}
	if err := sub.HandleMatchFound(payload); err != nil {
		t.Fatalf("second delivery error: %v", err)
	}
	// Idempotency is the usecase's responsibility — subscriber routes both deliveries
	if len(handler.matchFoundCalls) != 2 {
		t.Errorf("expected 2 calls to handler, got %d", len(handler.matchFoundCalls))
	}
}

func TestMatchExhaustedRouting(t *testing.T) {
	handler := &fakeMatchHandler{}
	sub := infra.NewTaskEventSubscriber(handler)

	payload, _ := json.Marshal(map[string]string{"task_id": "t1"})
	if err := sub.HandleMatchExhausted(payload); err != nil {
		t.Fatalf("error: %v", err)
	}
	if len(handler.exhaustedCalls) != 1 || handler.exhaustedCalls[0] != "t1" {
		t.Errorf("expected exhausted call with t1, got %v", handler.exhaustedCalls)
	}
}
