package infra

import (
	"encoding/json"
	"fmt"
)

type MatchEventHandler interface {
	HandleMatchFound(taskID, workerID string) error
	HandleMatchExhausted(taskID string) error
}

type TaskEventSubscriber struct {
	handler MatchEventHandler
}

func NewTaskEventSubscriber(handler MatchEventHandler) *TaskEventSubscriber {
	return &TaskEventSubscriber{handler: handler}
}

func (s *TaskEventSubscriber) HandleMatchFound(payload []byte) error {
	var ev struct {
		TaskID   string `json:"task_id"`
		WorkerID string `json:"worker_id"`
	}
	if err := json.Unmarshal(payload, &ev); err != nil {
		return fmt.Errorf("match.found: unmarshal: %w", err)
	}
	return s.handler.HandleMatchFound(ev.TaskID, ev.WorkerID)
}

func (s *TaskEventSubscriber) HandleMatchExhausted(payload []byte) error {
	var ev struct {
		TaskID string `json:"task_id"`
	}
	if err := json.Unmarshal(payload, &ev); err != nil {
		return fmt.Errorf("match.exhausted: unmarshal: %w", err)
	}
	return s.handler.HandleMatchExhausted(ev.TaskID)
}
