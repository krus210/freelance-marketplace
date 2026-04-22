package main

import (
	"fmt"
	"log"
	"net"
	"os"

	reviewv1 "github.com/sskorolev/freelance-marketplace/gen/review/v1"
	"github.com/sskorolev/freelance-marketplace/services/review-service/handler"
	"github.com/sskorolev/freelance-marketplace/services/review-service/repository"
	"github.com/sskorolev/freelance-marketplace/services/review-service/usecase"
	"google.golang.org/grpc"
	"google.golang.org/grpc/reflection"
)

const defaultPort = "50058"

func main() {
	port := os.Getenv("PORT")
	if port == "" {
		port = defaultPort
	}

	lis, err := net.Listen("tcp", ":"+port)
	if err != nil {
		log.Fatalf("failed to listen: %v", err)
	}

	repo := repository.NewMemoryReviewRepository()
	uc := usecase.NewReviewUseCase(repo)
	h := handler.NewReviewHandler(uc)

	s := grpc.NewServer()
	reviewv1.RegisterReviewServiceServer(s, h)
	reflection.Register(s)

	log.Println(fmt.Sprintf("review-service listening on :%s", port))
	if err := s.Serve(lis); err != nil {
		log.Fatalf("failed to serve: %v", err)
	}
}
