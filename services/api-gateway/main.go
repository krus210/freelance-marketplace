package main

import (
	"log"
	"net"
	"net/http"
	"os"

	gatewayv1 "github.com/sskorolev/freelance-marketplace/gen/api-gateway/v1"
	taskv1 "github.com/sskorolev/freelance-marketplace/gen/task/v1"
	workerfacadev1 "github.com/sskorolev/freelance-marketplace/gen/worker-facade/v1"
	"github.com/sskorolev/freelance-marketplace/services/api-gateway/gateway"
	"github.com/sskorolev/freelance-marketplace/services/api-gateway/handler"
	"github.com/sskorolev/freelance-marketplace/services/api-gateway/usecase"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/reflection"
)

const (
	defaultHTTPPort         = "8080"
	defaultGRPCPort         = "50051"
	defaultTaskServiceAddr  = "localhost:50052"
	defaultFacadeServiceAddr = "localhost:50054"
)

func main() {
	httpPort := os.Getenv("HTTP_PORT")
	if httpPort == "" {
		httpPort = defaultHTTPPort
	}
	grpcPort := os.Getenv("PORT")
	if grpcPort == "" {
		grpcPort = defaultGRPCPort
	}
	taskAddr := os.Getenv("TASK_SERVICE_ADDR")
	if taskAddr == "" {
		taskAddr = defaultTaskServiceAddr
	}
	facadeAddr := os.Getenv("FACADE_SERVICE_ADDR")
	if facadeAddr == "" {
		facadeAddr = defaultFacadeServiceAddr
	}

	taskConn, err := grpc.NewClient(taskAddr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		log.Fatalf("failed to connect to task-service: %v", err)
	}
	defer taskConn.Close()

	facadeConn, err := grpc.NewClient(facadeAddr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		log.Fatalf("failed to connect to worker-facade: %v", err)
	}
	defer facadeConn.Close()

	taskGW := gateway.NewTaskGateway(taskv1.NewTaskServiceClient(taskConn))
	facadeGW := gateway.NewFacadeGateway(workerfacadev1.NewWorkerFacadeServiceClient(facadeConn))
	uc := usecase.NewGatewayUseCase(taskGW, facadeGW)
	grpcHandler := handler.NewGatewayGRPCHandler(uc)
	httpHandler := handler.NewGatewayHTTPHandler(uc)

	go func() {
		lis, err := net.Listen("tcp", ":"+grpcPort)
		if err != nil {
			log.Fatalf("failed to listen on gRPC port %s: %v", grpcPort, err)
		}
		s := grpc.NewServer()
		gatewayv1.RegisterGatewayServiceServer(s, grpcHandler)
		reflection.Register(s)
		log.Printf("api-gateway gRPC server listening on :%s", grpcPort)
		if err := s.Serve(lis); err != nil {
			log.Fatalf("gRPC server failed: %v", err)
		}
	}()

	mux := http.NewServeMux()
	mux.HandleFunc("/api/v1/tasks", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			httpHandler.HandleCreateTask(w, r)
			return
		}
		httpHandler.HandleListTasks(w, r)
	})
	mux.HandleFunc("/api/v1/tasks/", httpHandler.HandleGetTask)
	mux.HandleFunc("/api/v1/tasks/reject", httpHandler.HandleRejectOffer)

	log.Printf("api-gateway HTTP server listening on :%s", httpPort)
	if err := http.ListenAndServe(":"+httpPort, mux); err != nil {
		log.Fatalf("HTTP server failed: %v", err)
	}
}
