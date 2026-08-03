package domain

import "testing"

func TestTask_Reject_Valid(t *testing.T) {
	task := &Task{
		ID:               "task-1",
		Status:           TaskStatusAssigned,
		AssignedWorkerID: "worker-1",
		ReassignmentCount: 2,
	}

	if err := task.Reject("worker-1"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if task.Status != TaskStatusOpen {
		t.Errorf("status = %q, want %q", task.Status, TaskStatusOpen)
	}
	if task.AssignedWorkerID != "" {
		t.Errorf("assigned_worker_id = %q, want empty", task.AssignedWorkerID)
	}
	if task.ReassignmentCount != 3 {
		t.Errorf("reassignment_count = %d, want 3", task.ReassignmentCount)
	}
}

func TestTask_Reject_MismatchedWorker(t *testing.T) {
	task := &Task{
		ID:               "task-1",
		Status:           TaskStatusAssigned,
		AssignedWorkerID: "worker-1",
		ReassignmentCount: 0,
	}

	err := task.Reject("worker-99")
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	invalid, ok := err.(*ErrInvalidStatus)
	if !ok {
		t.Fatalf("error type = %T, want *ErrInvalidStatus", err)
	}
	if task.Status != TaskStatusAssigned || task.AssignedWorkerID != "worker-1" || task.ReassignmentCount != 0 {
		t.Errorf("state changed despite invalid reject: %+v", task)
	}
	_ = invalid
}

func TestTask_Reject_NonAssignedTask(t *testing.T) {
	task := &Task{ID: "task-1", Status: TaskStatusOpen}

	if err := task.Reject("worker-1"); err == nil {
		t.Fatal("expected error rejecting an open task")
	}
}

func TestTask_Fail_FromOpen(t *testing.T) {
	task := &Task{ID: "task-1", Status: TaskStatusOpen}
	if err := task.Fail(); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if task.Status != TaskStatusFailed {
		t.Errorf("status = %q, want %q", task.Status, TaskStatusFailed)
	}
}

func TestTask_Fail_FromAssigned(t *testing.T) {
	task := &Task{ID: "task-1", Status: TaskStatusAssigned, AssignedWorkerID: "worker-1"}
	if err := task.Fail(); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if task.Status != TaskStatusFailed {
		t.Errorf("status = %q, want %q", task.Status, TaskStatusFailed)
	}
	if task.AssignedWorkerID != "" {
		t.Errorf("assigned_worker_id = %q, want empty", task.AssignedWorkerID)
	}
}

func TestTask_Fail_AlreadyFailed(t *testing.T) {
	task := &Task{ID: "task-1", Status: TaskStatusFailed}
	if err := task.Fail(); err == nil {
		t.Fatal("expected error failing an already-failed task")
	}
}
