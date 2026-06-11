package usecase_test

import (
	"errors"
	"testing"

	"github.com/sskorolev/freelance-marketplace/services/task-service/domain"
	"github.com/sskorolev/freelance-marketplace/services/task-service/usecase"
)

func TestEC006_CreateTaskMissingCityID(t *testing.T) {
	repo := newFakeRepo()
	uc := usecase.NewTaskUseCase(repo)

	_, err := uc.CreateTask("fix something", "client-1", "Moscow", "")
	if err == nil {
		t.Fatal("expected error for missing city_id, got nil")
	}
	if !errors.Is(err, domain.ErrInvalidInput) {
		t.Errorf("expected ErrInvalidInput, got %v", err)
	}
}

func TestCreateTask_WithCityID(t *testing.T) {
	repo := newFakeRepo()
	uc := usecase.NewTaskUseCase(repo)

	id, err := uc.CreateTask("fix something", "client-1", "Moscow", "city-msk")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if id == "" {
		t.Error("expected non-empty task id")
	}
	task, err := repo.GetByID(id)
	if err != nil {
		t.Fatalf("task not found: %v", err)
	}
	if task.CityID != "city-msk" {
		t.Errorf("expected CityID=city-msk, got %q", task.CityID)
	}
	if len(repo.outbox) == 0 || repo.outbox[0].subject != usecase.SubjectTaskCreated {
		t.Error("expected task.created outbox event")
	}
}
