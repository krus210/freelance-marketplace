package main

import (
	"fmt"
	"log"
	"net"
	"os"
	"time"

	portfoliov1 "github.com/sskorolev/freelance-marketplace/gen/portfolio/v1"
	"github.com/sskorolev/freelance-marketplace/services/portfolio-service/handler"
	"github.com/sskorolev/freelance-marketplace/services/portfolio-service/repository"
	"github.com/sskorolev/freelance-marketplace/services/portfolio-service/usecase"
	"google.golang.org/grpc"
	"google.golang.org/grpc/reflection"
)

const defaultPort = "50056"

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
	uc := usecase.NewPortfolioUseCase(repo)
	h := handler.NewPortfolioHandler(uc)

	s := grpc.NewServer()
	portfoliov1.RegisterPortfolioServiceServer(s, h)
	reflection.Register(s)

	log.Printf("[%s] portfolio-service listening on :%s", time.Now().Format(time.RFC3339), port)
	if err := s.Serve(lis); err != nil {
		log.Fatalf("failed to serve: %v", err)
	}
}
