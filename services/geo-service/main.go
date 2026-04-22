package main

import (
	"fmt"
	"log"
	"net"
	"os"

	geov1 "github.com/sskorolev/freelance-marketplace/gen/geo/v1"
	"github.com/sskorolev/freelance-marketplace/services/geo-service/handler"
	"github.com/sskorolev/freelance-marketplace/services/geo-service/repository"
	"github.com/sskorolev/freelance-marketplace/services/geo-service/usecase"
	"google.golang.org/grpc"
	"google.golang.org/grpc/reflection"
)

const defaultPort = "50060"

func main() {
	port := os.Getenv("PORT")
	if port == "" {
		port = defaultPort
	}

	lis, err := net.Listen("tcp", fmt.Sprintf(":%s", port))
	if err != nil {
		log.Fatalf("failed to listen: %v", err)
	}

	repo := repository.NewMemoryRepo()
	uc := usecase.NewGeoUseCase(repo)
	h := handler.NewGeoHandler(uc)

	s := grpc.NewServer()
	geov1.RegisterGeoServiceServer(s, h)
	reflection.Register(s)

	log.Printf("geo-service listening on :%s", port)
	if err := s.Serve(lis); err != nil {
		log.Fatalf("failed to serve: %v", err)
	}
}
