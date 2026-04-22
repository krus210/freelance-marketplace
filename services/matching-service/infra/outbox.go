package infra

import (
	"context"
	"log"
	"time"

	"github.com/nats-io/nats.go"
	"github.com/sskorolev/freelance-marketplace/services/matching-service/domain"
)

const defaultOutboxInterval = 100 * time.Millisecond

type OutboxPoller interface {
	PollEvents() []domain.OutboxEvent
	MarkPublished(eventID string)
}

type OutboxPublisher struct {
	nc       *nats.Conn
	repo     OutboxPoller
	interval time.Duration
}

func NewOutboxPublisher(nc *nats.Conn, repo OutboxPoller) *OutboxPublisher {
	return &OutboxPublisher{
		nc:       nc,
		repo:     repo,
		interval: defaultOutboxInterval,
	}
}

func (p *OutboxPublisher) Start(ctx context.Context) {
	ticker := time.NewTicker(p.interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			events := p.repo.PollEvents()
			for _, e := range events {
				if err := p.nc.Publish(e.Subject, e.Payload); err != nil {
					log.Printf("outbox: failed to publish event %s to %s: %v", e.ID, e.Subject, err)
					continue
				}
				if err := p.nc.Flush(); err != nil {
					log.Printf("outbox: flush failed for event %s: %v", e.ID, err)
					continue
				}
				p.repo.MarkPublished(e.ID)
				log.Printf("outbox: published event %s to %s", e.ID, e.Subject)
			}
		}
	}
}
