package usecase

import (
	"testing"

	"github.com/sskorolev/freelance-marketplace/services/task-service/domain"
	"github.com/sskorolev/freelance-marketplace/services/task-service/repository"
)

func TestIncrementReassignment_Success(t *testing.T) {
	repo := repository.NewMemoryTaskRepository()
	uc := NewTaskUseCase(repo)
	count, err := uc.IncrementReassignment("task-1")
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if count != 1 {
		t.Errorf("expected count=1, got %d", count)
	}
}

func TestIncrementReassignment_NotFound(t *testing.T) {
	repo := repository.NewMemoryTaskRepository()
	uc := NewTaskUseCase(repo)
	_, err := uc.IncrementReassignment("nonexistent")
	if err == nil {
		t.Fatal("expected error for nonexistent task")
	}
}

func TestFailTask_Success(t *testing.T) {
	repo := repository.NewMemoryTaskRepository()
	uc := NewTaskUseCase(repo)
	err := uc.FailTask("task-1")
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	task, _ := uc.GetTask("task-1")
	if task.Status != domain.TaskStatusFailed {
		t.Errorf("expected status %q, got %q", domain.TaskStatusFailed, task.Status)
	}
}

func TestFailTask_NotFound(t *testing.T) {
	repo := repository.NewMemoryTaskRepository()
	uc := NewTaskUseCase(repo)
	err := uc.FailTask("nonexistent")
	if err == nil {
		t.Fatal("expected error for nonexistent task")
	}
}

func TestIncrementReassignment_AlreadyFailed(t *testing.T) {
	repo := repository.NewMemoryTaskRepository()
	uc := NewTaskUseCase(repo)
	_ = uc.FailTask("task-1")
	_, err := uc.IncrementReassignment("task-1")
	if err == nil {
		t.Fatal("expected error when incrementing already-failed task")
	}
}
