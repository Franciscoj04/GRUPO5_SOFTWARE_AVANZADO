package main

import (
	"fmt"
	"log"
	"net"
	"os"
	"strconv"

	// Ajusta GOMAXPROCS a la cuota de CPU del contenedor (Go < 1.25 usa los CPU del host
	// y el limite de 1 vCPU provoca throttling y latencias de cola altas).
	_ "go.uber.org/automaxprocs"
	"google.golang.org/grpc"
	"google.golang.org/grpc/health"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"

	eventospb "github.com/yoque/sa-practica2/services/go/internal/gen/eventospb"
	"github.com/yoque/sa-practica2/services/go/internal/server"
	"github.com/yoque/sa-practica2/services/go/internal/store"
)

const (
	defaultPort     = 50051
	defaultDataPath = "/app/data/eventos.json"
)

func main() {
	port := envInt("PORT", defaultPort)
	dataPath := envString("EVENTOS_DATA", defaultDataPath)

	events, err := store.Load(dataPath)
	if err != nil {
		log.Fatalf("no se pudieron cargar los eventos: %v", err)
	}

	listener, err := net.Listen("tcp", fmt.Sprintf(":%d", port))
	if err != nil {
		log.Fatalf("no se pudo abrir el puerto %d: %v", port, err)
	}

	grpcServer := grpc.NewServer()
	eventospb.RegisterEventoServiceServer(grpcServer, server.New(events))

	healthServer := health.NewServer()
	healthpb.RegisterHealthServer(grpcServer, healthServer)
	healthServer.SetServingStatus("", healthpb.HealthCheckResponse_SERVING)
	healthServer.SetServingStatus("eventos.v1.EventoService", healthpb.HealthCheckResponse_SERVING)

	log.Printf("servicio de eventos escuchando en :%d con %d eventos", port, events.Len())
	if err := grpcServer.Serve(listener); err != nil {
		log.Fatalf("servidor gRPC detenido: %v", err)
	}
}

func envString(name, fallback string) string {
	if value := os.Getenv(name); value != "" {
		return value
	}
	return fallback
}

func envInt(name string, fallback int) int {
	value := os.Getenv(name)
	if value == "" {
		return fallback
	}
	parsed, err := strconv.Atoi(value)
	if err != nil || parsed < 1 || parsed > 65535 {
		log.Printf("%s=%q no es un puerto válido; se usará %d", name, value, fallback)
		return fallback
	}
	return parsed
}
