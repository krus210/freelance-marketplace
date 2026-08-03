package main

import (
	"log"
	"net"
	"os"

	"github.com/nats-io/nats.go"
	notificationv1 "github.com/sskorolev/freelance-marketplace/gen/notification/v1"
	"github.com/sskorolev/freelance-marketplace/services/notification-service/handler"
	"github.com/sskorolev/freelance-marketplace/services/notification-service/infra"
	"github.com/sskorolev/freelance-marketplace/services/notification-service/repository"
	"github.com/sskorolev/freelance-marketplace/services/notification-service/usecase"
	"google.golang.org/grpc"
	"google.golang.org/grpc/reflection"
)

const (
	defaultPort    = "50062"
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

	repo := repository.NewMemoryNotificationRepository()

	nc, err := nats.Connect(natsURL)
	if err != nil {
		log.Printf("WARNING: failed to connect to NATS at %s: %v (continuing without NATS)", natsURL, err)
	} else {
		log.Printf("connected to NATS at %s", natsURL)
		defer nc.Close()
	}

	var uc *usecase.NotificationUseCase
	if nc != nil {
		publisher := infra.NewNATSPublisher(nc)
		uc = usecase.NewNotificationUseCaseWithPublisher(repo, repo, publisher)

		subscriber := infra.NewNATSSubscriber(nc)
		if err := subscriber.SubscribeMatchFound(uc); err != nil {
			log.Printf("WARNING: failed to subscribe to match.found: %v", err)
		}

		reassignedSubscriber := infra.NewTaskReassignedSubscriber(nc)
		if err := reassignedSubscriber.Subscribe(uc); err != nil {
			log.Printf("WARNING: failed to subscribe to task.reassigned: %v", err)
		}

		failedSubscriber := infra.NewTaskMatchFailedSubscriber(nc)
		if err := failedSubscriber.Subscribe(uc); err != nil {
			log.Printf("WARNING: failed to subscribe to task.match_failed: %v", err)
		}
	} else {
		uc = usecase.NewNotificationUseCase(repo, repo)
	}

	lis, err := net.Listen("tcp", ":"+port)
	if err != nil {
		log.Fatalf("failed to listen: %v", err)
	}

	s := grpc.NewServer()
	notificationv1.RegisterNotificationServiceServer(s, handler.NewNotificationHandler(uc))
	reflection.Register(s)

	log.Printf("notification-service listening on :%s", port)
	if err := s.Serve(lis); err != nil {
		log.Fatalf("failed to serve: %v", err)
	}
}
