package domain

import (
	"testing"
)

func TestTaskRejectionAndLimits(t *testing.T) {
	task := &Task{
		ID:                "task-1",
		Description:       "Test task",
		ClientID:          "client-1",
		City:              "moscow",
		Status:            TaskStatusOpen,
		AssignedWorkerID:  "",
		ReassignmentCount: 0,
	}

	// 1. Cannot reject an open task
	err := task.Reject("w1")
	if err == nil {
		t.Error("expected error when rejecting open task, got nil")
	}

	// 2. Assign task
	err = task.AssignTo("w1")
	if err != nil {
		t.Fatalf("expected no error on AssignTo, got %v", err)
	}
	if task.Status != TaskStatusAssigned || task.AssignedWorkerID != "w1" {
		t.Errorf("invalid task state after assignment: status=%s, worker=%s", task.Status, task.AssignedWorkerID)
	}

	// 3. First rejection (reassignment count = 1, status = open)
	err = task.Reject("w1")
	if err != nil {
		t.Fatalf("expected no error on Reject, got %v", err)
	}
	if task.Status != TaskStatusOpen || task.AssignedWorkerID != "" || task.ReassignmentCount != 1 {
		t.Errorf("invalid state after 1st rejection: status=%s, worker=%s, count=%d", task.Status, task.AssignedWorkerID, task.ReassignmentCount)
	}

	// 4. Second rejection
	_ = task.AssignTo("w2")
	_ = task.Reject("w2")
	if task.ReassignmentCount != 2 || task.Status != TaskStatusOpen {
		t.Errorf("invalid state after 2nd rejection: count=%d, status=%s", task.ReassignmentCount, task.Status)
	}

	// 5. Third rejection
	_ = task.AssignTo("w3")
	_ = task.Reject("w3")
	if task.ReassignmentCount != 3 || task.Status != TaskStatusOpen {
		t.Errorf("invalid state after 3rd rejection: count=%d, status=%s", task.ReassignmentCount, task.Status)
	}

	// 6. Fourth rejection -> transitions to Failed!
	_ = task.AssignTo("w4")
	_ = task.Reject("w4")
	if task.ReassignmentCount != 4 || task.Status != TaskStatusFailed || task.AssignedWorkerID != "" {
		t.Errorf("invalid state after 4th rejection (limit exceeded): count=%d, status=%s, worker=%s", task.ReassignmentCount, task.Status, task.AssignedWorkerID)
	}
}
