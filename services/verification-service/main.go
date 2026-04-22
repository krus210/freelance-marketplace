package main

import (
	"fmt"
	"log"
	"net"
	"os"
	"time"

	verificationv1 "github.com/sskorolev/freelance-marketplace/gen/verification/v1"
	"github.com/sskorolev/freelance-marketplace/services/verification-service/handler"
	"github.com/sskorolev/freelance-marketplace/services/verification-service/repository"
	"github.com/sskorolev/freelance-marketplace/services/verification-service/usecase"
	"google.golang.org/grpc"
	"google.golang.org/grpc/reflection"
)

const defaultPort = "50057"

func main() {
	port := os.Getenv("PORT")
	if port == "" {
		port = defaultPort
	}

	lis, err := net.Listen("tcp", fmt.Sprintf(":%s", port))
	if err != nil {
		log.Fatalf("failed to listen: %v", err)
	}

	repo := repository.NewMemoryRepository()
	uc := usecase.NewVerificationUseCase(repo)
	h := handler.NewGRPCHandler(uc)

	s := grpc.NewServer()
	verificationv1.RegisterVerificationServiceServer(s, h)
	reflection.Register(s)

	log.Printf("[%s] verification-service listening on :%s", time.Now().Format(time.RFC3339), port)
	if err := s.Serve(lis); err != nil {
		log.Fatalf("failed to serve: %v", err)
	}
}
