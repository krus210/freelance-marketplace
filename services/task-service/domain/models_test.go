package domain

import "testing"

func TestTask_Fail_FromOpen(t *testing.T) {
	task := &Task{ID: "t1", Status: TaskStatusOpen}
	if err := task.Fail(); err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if task.Status != TaskStatusFailed {
		t.Errorf("expected status %q, got %q", TaskStatusFailed, task.Status)
	}
}

func TestTask_Fail_FromAssigned(t *testing.T) {
	task := &Task{ID: "t1", Status: TaskStatusAssigned}
	if err := task.Fail(); err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if task.Status != TaskStatusFailed {
		t.Errorf("expected status %q, got %q", TaskStatusFailed, task.Status)
	}
}

func TestTask_Fail_FromFailed(t *testing.T) {
	task := &Task{ID: "t1", Status: TaskStatusFailed}
	err := task.Fail()
	if err == nil {
		t.Fatal("expected error when failing already-failed task, got nil")
	}
}
