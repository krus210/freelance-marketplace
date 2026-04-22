package main

import (
	"fmt"
	"log"
	"net"
	"os"

	skillanalyzerv1 "github.com/sskorolev/freelance-marketplace/gen/skill-analyzer/v1"
	"github.com/sskorolev/freelance-marketplace/services/skill-analyzer/handler"
	"github.com/sskorolev/freelance-marketplace/services/skill-analyzer/usecase"
	"google.golang.org/grpc"
	"google.golang.org/grpc/reflection"
)

const defaultPort = "50059"

func main() {
	port := os.Getenv("PORT")
	if port == "" {
		port = defaultPort
	}

	lis, err := net.Listen("tcp", fmt.Sprintf(":%s", port))
	if err != nil {
		log.Fatalf("failed to listen: %v", err)
	}

	uc := usecase.NewAnalyzerUseCase()
	h := handler.NewSkillAnalyzerHandler(uc)

	s := grpc.NewServer()
	skillanalyzerv1.RegisterSkillAnalyzerServiceServer(s, h)
	reflection.Register(s)

	log.Printf("skill-analyzer listening on :%s", port)
	if err := s.Serve(lis); err != nil {
		log.Fatalf("failed to serve: %v", err)
	}
}
