package domain

import "fmt"

const (
	minRating = 1
	maxRating = 5
)

type ErrInvalidRating struct {
	Value int32
}

func (e *ErrInvalidRating) Error() string {
	return fmt.Sprintf("rating %d is outside valid range [%d, %d]", e.Value, minRating, maxRating)
}

func ValidateRating(value int32) error {
	if value < minRating || value > maxRating {
		return &ErrInvalidRating{Value: value}
	}
	return nil
}

type Review struct {
	ID         string
	WorkerID   string
	AuthorID   string
	AuthorName string
	Rating     int32
	Comment    string
	CreatedAt  string
}

type AverageRating struct {
	WorkerID string
	Average  float64
	Count    int32
}

func (a *AverageRating) HasReviews() bool {
	return a.Count > 0
}
