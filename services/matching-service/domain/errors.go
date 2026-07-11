package domain

import "fmt"

type ErrNotFound struct {
	Entity string
	ID     string
}

func (e *ErrNotFound) Error() string {
	return fmt.Sprintf("%s %s not found", e.Entity, e.ID)
}

func NewMatchNotFound(id string) error {
	return &ErrNotFound{Entity: "match", ID: id}
}

func NewTaskNotFound(id string) error {
	return &ErrNotFound{Entity: "task", ID: id}
}
