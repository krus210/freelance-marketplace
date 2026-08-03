package main

import (
	"context"
	"fmt"
	"log"
	"net"
	"os"

	"github.com/nats-io/nats.go"
	portfoliov1 "github.com/sskorolev/freelance-marketplace/gen/portfolio/v1"
	verificationv1 "github.com/sskorolev/freelance-marketplace/gen/verification/v1"
	workerfacadev1 "github.com/sskorolev/freelance-marketplace/gen/worker-facade/v1"
	workerprofilev1 "github.com/sskorolev/freelance-marketplace/gen/worker-profile/v1"
	"github.com/sskorolev/freelance-marketplace/services/worker-facade/gateway"
	"github.com/sskorolev/freelance-marketplace/services/worker-facade/handler"
	"github.com/sskorolev/freelance-marketplace/services/worker-facade/infra"
	"github.com/sskorolev/freelance-marketplace/services/worker-facade/repository"
	"github.com/sskorolev/freelance-marketplace/services/worker-facade/usecase"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/reflection"
)

const (
	defaultPort              = "50054"
	defaultWorkerProfileAddr = "localhost:50055"
	defaultPortfolioAddr     = "localhost:50056"
	defaultVerificationAddr  = "localhost:50057"
	defaultNATSURL           = "nats://localhost:4222"
)

func getEnvOrDefault(key, defaultVal string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return defaultVal
}

func main() {
	port := os.Getenv("PORT")
	if port == "" {
		port = defaultPort
	}

	profileAddr := getEnvOrDefault("WORKER_PROFILE_ADDR", defaultWorkerProfileAddr)
	portfolioAddr := getEnvOrDefault("PORTFOLIO_ADDR", defaultPortfolioAddr)
	verificationAddr := getEnvOrDefault("VERIFICATION_ADDR", defaultVerificationAddr)

	dialOpts := grpc.WithTransportCredentials(insecure.NewCredentials())

	profileConn, err := grpc.NewClient(profileAddr, dialOpts)
	if err != nil {
		log.Fatalf("failed to connect to worker-profile: %v", err)
	}
	defer profileConn.Close()

	portfolioConn, err := grpc.NewClient(portfolioAddr, dialOpts)
	if err != nil {
		log.Fatalf("failed to connect to portfolio: %v", err)
	}
	defer portfolioConn.Close()

	verificationConn, err := grpc.NewClient(verificationAddr, dialOpts)
	if err != nil {
		log.Fatalf("failed to connect to verification: %v", err)
	}
	defer verificationConn.Close()

	profileGW := gateway.NewProfileGateway(workerprofilev1.NewWorkerProfileServiceClient(profileConn))
	portfolioGW := gateway.NewPortfolioGateway(portfoliov1.NewPortfolioServiceClient(portfolioConn))
	verificationGW := gateway.NewVerificationGateway(verificationv1.NewVerificationServiceClient(verificationConn))

	workerRepo := repository.NewMemoryWorkerRepository()
	uc := usecase.NewFacadeUseCase(profileGW, portfolioGW, verificationGW, workerRepo)
	h := handler.NewFacadeHandler(uc)

	natsURL := getEnvOrDefault("NATS_URL", defaultNATSURL)
	nc, err := nats.Connect(natsURL)
	if err != nil {
		log.Printf("WARNING: failed to connect to NATS at %s: %v (continuing without NATS)", natsURL, err)
	} else {
		log.Printf("connected to NATS at %s", natsURL)
		defer nc.Close()

		outbox := infra.NewOutboxPublisher(nc, workerRepo)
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
	workerfacadev1.RegisterWorkerFacadeServiceServer(s, h)
	reflection.Register(s)

	log.Println(fmt.Sprintf("worker-facade listening on :%s", port))
	if err := s.Serve(lis); err != nil {
		log.Fatalf("failed to serve: %v", err)
	}
}
