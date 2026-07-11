package repository

import (
	"testing"
)

func TestIncrementReassignment_Success(t *testing.T) {
	repo := NewMemoryTaskRepository()
	task, err := repo.IncrementReassignment("task-1")
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if task.ReassignmentCount != 1 {
		t.Errorf("expected reassignment_count=1, got %d", task.ReassignmentCount)
	}
	task, err = repo.IncrementReassignment("task-1")
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if task.ReassignmentCount != 2 {
		t.Errorf("expected reassignment_count=2, got %d", task.ReassignmentCount)
	}
}

func TestIncrementReassignment_NotFound(t *testing.T) {
	repo := NewMemoryTaskRepository()
	_, err := repo.IncrementReassignment("nonexistent")
	if err == nil {
		t.Fatal("expected error for nonexistent task, got nil")
	}
}

func TestUpdate_Fail(t *testing.T) {
	repo := NewMemoryTaskRepository()
	task, _ := repo.GetByID("task-1")
	task.Status = "failed"
	if err := repo.Update(task); err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	updated, _ := repo.GetByID("task-1")
	if updated.Status != "failed" {
		t.Errorf("expected status 'failed', got %q", updated.Status)
	}
}
