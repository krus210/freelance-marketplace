package main

import (
	"fmt"
	"log"
	"net"
	"os"

	configv1 "github.com/sskorolev/freelance-marketplace/gen/config/v1"
	"github.com/sskorolev/freelance-marketplace/services/config-service/handler"
	"github.com/sskorolev/freelance-marketplace/services/config-service/repository"
	"github.com/sskorolev/freelance-marketplace/services/config-service/usecase"
	"google.golang.org/grpc"
	"google.golang.org/grpc/reflection"
)

const defaultPort = "50061"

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
	uc := usecase.NewConfigUseCase(repo)
	h := handler.NewConfigHandler(uc)

	s := grpc.NewServer()
	configv1.RegisterConfigServiceServer(s, h)
	reflection.Register(s)

	log.Printf("config-service listening on :%s", port)
	if err := s.Serve(lis); err != nil {
		log.Fatalf("failed to serve: %v", err)
	}
}
