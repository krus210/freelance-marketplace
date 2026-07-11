package repository

import "testing"

func TestMarkRejectionProcessed_New(t *testing.T) {
	repo := NewMemoryNotificationRepository()
	if !repo.MarkRejectionProcessed("w1", "task-1") {
		t.Error("expected first rejection to be processed (true)")
	}
}

func TestMarkRejectionProcessed_Duplicate(t *testing.T) {
	repo := NewMemoryNotificationRepository()
	repo.MarkRejectionProcessed("w1", "task-1")
	if repo.MarkRejectionProcessed("w1", "task-1") {
		t.Error("expected duplicate rejection to NOT be processed (false)")
	}
}

func TestMarkRejectionProcessed_DifferentTask(t *testing.T) {
	repo := NewMemoryNotificationRepository()
	repo.MarkRejectionProcessed("w1", "task-1")
	if !repo.MarkRejectionProcessed("w1", "task-2") {
		t.Error("expected same worker different task to be processed (true)")
	}
}
