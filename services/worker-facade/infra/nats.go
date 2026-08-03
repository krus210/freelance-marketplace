package infra

import "github.com/nats-io/nats.go"

type NATSPublisher struct {
	nc *nats.Conn
}

func NewNATSPublisher(nc *nats.Conn) *NATSPublisher {
	return &NATSPublisher{nc: nc}
}

func (p *NATSPublisher) Publish(subject string, payload []byte) error {
	return p.nc.Publish(subject, payload)
}

type NoopPublisher struct{}

func (p *NoopPublisher) Publish(_ string, _ []byte) error { return nil }
