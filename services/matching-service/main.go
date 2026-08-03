package main

import (
	"context"
	"log"
	"net"
	"os"

	"github.com/nats-io/nats.go"
	matchingv1 "github.com/sskorolev/freelance-marketplace/gen/matching/v1"
	geov1 "github.com/sskorolev/freelance-marketplace/gen/geo/v1"
	reviewv1 "github.com/sskorolev/freelance-marketplace/gen/review/v1"
	skillanalyzerv1 "github.com/sskorolev/freelance-marketplace/gen/skill-analyzer/v1"
	workerfacadev1 "github.com/sskorolev/freelance-marketplace/gen/worker-facade/v1"
	taskv1 "github.com/sskorolev/freelance-marketplace/gen/task/v1"
	"github.com/sskorolev/freelance-marketplace/services/matching-service/gateway"
	"github.com/sskorolev/freelance-marketplace/services/matching-service/handler"
	"github.com/sskorolev/freelance-marketplace/services/matching-service/infra"
	"github.com/sskorolev/freelance-marketplace/services/matching-service/repository"
	"github.com/sskorolev/freelance-marketplace/services/matching-service/usecase"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/reflection"
)

const (
	defaultPort              = "50053"
	defaultSkillAnalyzerAddr = "localhost:50059"
	defaultWorkerFacadeAddr  = "localhost:50054"
	defaultReviewServiceAddr = "localhost:50058"
	defaultGeoServiceAddr    = "localhost:50060"
	defaultTaskServiceAddr   = "localhost:50052"
	defaultNATSURL           = "nats://localhost:4222"
)

func main() {
	port := getEnvOrDefault("PORT", defaultPort)
	skillAnalyzerAddr := getEnvOrDefault("SKILL_ANALYZER_ADDR", defaultSkillAnalyzerAddr)
	workerFacadeAddr := getEnvOrDefault("WORKER_FACADE_ADDR", defaultWorkerFacadeAddr)
	reviewServiceAddr := getEnvOrDefault("REVIEW_SERVICE_ADDR", defaultReviewServiceAddr)
	geoServiceAddr := getEnvOrDefault("GEO_SERVICE_ADDR", defaultGeoServiceAddr)
	taskServiceAddr := getEnvOrDefault("TASK_SERVICE_ADDR", defaultTaskServiceAddr)
	natsURL := getEnvOrDefault("NATS_URL", defaultNATSURL)

	dialOpts := grpc.WithTransportCredentials(insecure.NewCredentials())

	skillAnalyzerConn, err := grpc.NewClient(skillAnalyzerAddr, dialOpts)
	if err != nil {
		log.Fatalf("failed to connect to skill-analyzer: %v", err)
	}
	defer skillAnalyzerConn.Close()

	workerFacadeConn, err := grpc.NewClient(workerFacadeAddr, dialOpts)
	if err != nil {
		log.Fatalf("failed to connect to worker-facade: %v", err)
	}
	defer workerFacadeConn.Close()

	reviewConn, err := grpc.NewClient(reviewServiceAddr, dialOpts)
	if err != nil {
		log.Fatalf("failed to connect to review-service: %v", err)
	}
	defer reviewConn.Close()

	geoConn, err := grpc.NewClient(geoServiceAddr, dialOpts)
	if err != nil {
		log.Fatalf("failed to connect to geo-service: %v", err)
	}
	defer geoConn.Close()

	taskConn, err := grpc.NewClient(taskServiceAddr, dialOpts)
	if err != nil {
		log.Fatalf("failed to connect to task-service: %v", err)
	}
	defer taskConn.Close()

	analyzerGW := gateway.NewSkillAnalyzerGateway(skillanalyzerv1.NewSkillAnalyzerServiceClient(skillAnalyzerConn))
	searcherGW := gateway.NewWorkerFacadeGateway(workerfacadev1.NewWorkerFacadeServiceClient(workerFacadeConn))
	ratingsGW := gateway.NewReviewGateway(reviewv1.NewReviewServiceClient(reviewConn))
	geoGW := gateway.NewGeoGateway(geov1.NewGeoServiceClient(geoConn))
	taskGW := gateway.NewTaskServiceGateway(taskv1.NewTaskServiceClient(taskConn))

	nc, err := nats.Connect(natsURL)
	if err != nil {
		log.Printf("WARNING: failed to connect to NATS at %s: %v (continuing without NATS)", natsURL, err)
	} else {
		log.Printf("connected to NATS at %s", natsURL)
		defer nc.Close()
	}

	repo := repository.NewMemoryMatchRepository()
	uc := usecase.NewMatchingUseCase(repo, analyzerGW, searcherGW, ratingsGW, geoGW, taskGW)
	h := handler.NewMatchingHandler(uc)

	if nc != nil {
		subscriber := infra.NewNATSSubscriber(nc)
		if err := subscriber.SubscribeTaskCreated(uc); err != nil {
			log.Printf("WARNING: failed to subscribe to task.created: %v", err)
		}

		rejectionSubscriber := infra.NewRejectionSubscriber(nc)
		if err := rejectionSubscriber.SubscribeOfferRejected(uc); err != nil {
			log.Printf("WARNING: failed to subscribe to offer.rejected: %v", err)
		}

		outbox := infra.NewOutboxPublisher(nc, repo)
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		go outbox.Start(ctx)
		log.Printf("outbox publisher started")
	}

	lis, err := net.Listen("tcp", ":"+port)
	if err != nil {
		log.Fatalf("failed to listen: %v", err)
	}

	s := grpc.NewServer()
	matchingv1.RegisterMatchingServiceServer(s, h)
	reflection.Register(s)

	log.Printf("matching-service listening on :%s", port)
	if err := s.Serve(lis); err != nil {
		log.Fatalf("failed to serve: %v", err)
	}
}

func getEnvOrDefault(key, defaultVal string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return defaultVal
}
