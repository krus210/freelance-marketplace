package domain_test

import (
	"testing"
	"github.com/sskorolev/freelance-marketplace/services/task-service/domain"
)

func TestRecordRejection_incrementsCount(t *testing.T) {
	task := &domain.Task{ID: "t1", Status: domain.TaskStatusOpen}
	dup := task.RecordRejection("worker-1")
	if dup { t.Fatal("expected not a duplicate on first call") }
	if task.ReassignmentCount != 1 { t.Fatalf("expected count 1, got %d", task.ReassignmentCount) }
}

func TestRecordRejection_idempotent(t *testing.T) {
	task := &domain.Task{ID: "t1", Status: domain.TaskStatusOpen}
	task.RecordRejection("worker-1")
	dup := task.RecordRejection("worker-1")
	if !dup { t.Fatal("expected duplicate on second call with same worker") }
	if task.ReassignmentCount != 1 { t.Fatalf("expected count still 1, got %d", task.ReassignmentCount) }
}

func TestExhaustedCandidates(t *testing.T) {
	task := &domain.Task{ID: "t1", Status: domain.TaskStatusOpen}
	for i, id := range []string{"w1", "w2", "w3", "w4"} {
		task.RecordRejection(id)
		if i < 3 && task.ExhaustedCandidates() {
			t.Fatalf("should not be exhausted at count %d", task.ReassignmentCount)
		}
	}
	if !task.ExhaustedCandidates() {
		t.Fatal("expected exhausted at count 4")
	}
}

func TestFail_setsStatus(t *testing.T) {
	task := &domain.Task{ID: "t1", Status: domain.TaskStatusOpen}
	task.Fail()
	if task.Status != domain.TaskStatusFailed { t.Fatalf("expected status 'failed', got %q", task.Status) }
}
