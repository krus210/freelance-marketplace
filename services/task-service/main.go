package main

import (
	"context"
	"log"
	"net"
	"os"

	"github.com/nats-io/nats.go"
	taskv1 "github.com/sskorolev/freelance-marketplace/gen/task/v1"
	"github.com/sskorolev/freelance-marketplace/services/task-service/handler"
	"github.com/sskorolev/freelance-marketplace/services/task-service/infra"
	"github.com/sskorolev/freelance-marketplace/services/task-service/repository"
	"github.com/sskorolev/freelance-marketplace/services/task-service/usecase"
	"google.golang.org/grpc"
	"google.golang.org/grpc/reflection"
)

const (
	defaultPort    = "50052"
	defaultNATSURL = "nats://localhost:4222"
)

func main() {
	port := os.Getenv("PORT")
	if port == "" {
		port = defaultPort
	}
	natsURL := os.Getenv("NATS_URL")
	if natsURL == "" {
		natsURL = defaultNATSURL
	}

	var nc *nats.Conn
	nc, err := nats.Connect(natsURL)
	if err != nil {
		log.Printf("WARNING: failed to connect to NATS at %s: %v (continuing without NATS)", natsURL, err)
	} else {
		log.Printf("connected to NATS at %s", natsURL)
		defer nc.Close()
	}

	repo := repository.NewMemoryTaskRepository()
	uc := usecase.NewTaskUseCase(repo)
	h := handler.NewTaskHandler(uc)

	if nc != nil {
		outbox := infra.NewOutboxPublisher(nc, repo)
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		go outbox.Start(ctx)
		log.Printf("outbox publisher started")

		subscriber := infra.NewNATSSubscriber(nc)
		if err := subscriber.SubscribeOfferRejected(uc); err != nil {
			log.Printf("WARNING: failed to subscribe to offer.rejected: %v", err)
		}
		if err := subscriber.SubscribeMatchNotFound(uc); err != nil {
			log.Printf("WARNING: failed to subscribe to match.not_found: %v", err)
		}
	}

	lis, err := net.Listen("tcp", ":"+port)
	if err != nil {
		log.Fatalf("failed to listen: %v", err)
	}

	s := grpc.NewServer()
	taskv1.RegisterTaskServiceServer(s, h)
	reflection.Register(s)

	log.Printf("task-service listening on :%s", port)
	if err := s.Serve(lis); err != nil {
		log.Fatalf("failed to serve: %v", err)
	}
}
