package main

import (
	"fmt"
	"log"
	"net"
	"os"
	"time"

	workerprofilev1 "github.com/sskorolev/freelance-marketplace/gen/worker-profile/v1"
	"github.com/sskorolev/freelance-marketplace/services/worker-profile/handler"
	"github.com/sskorolev/freelance-marketplace/services/worker-profile/repository"
	"github.com/sskorolev/freelance-marketplace/services/worker-profile/usecase"
	"google.golang.org/grpc"
	"google.golang.org/grpc/reflection"
)

const defaultPort = "50055"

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
	uc := usecase.NewProfileUseCase(repo)
	h := handler.NewGRPCHandler(uc)

	s := grpc.NewServer()
	workerprofilev1.RegisterWorkerProfileServiceServer(s, h)
	reflection.Register(s)

	log.Printf("[%s] worker-profile service listening on :%s", time.Now().Format(time.RFC3339), port)
	if err := s.Serve(lis); err != nil {
		log.Fatalf("failed to serve: %v", err)
	}
}
