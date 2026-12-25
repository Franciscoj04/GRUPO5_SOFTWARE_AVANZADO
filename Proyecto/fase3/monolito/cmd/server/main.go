package main

import (
	"context"
	"log/slog"
	"net/http"
	"net"
	"os"

	"ticketera/internal/bootstrap"
	"ticketera/internal/platform/auth"
	"ticketera/internal/platform/avro"
	"ticketera/internal/platform/db"
	"ticketera/internal/platform/events"
	"ticketera/internal/platform/logger"
	"ticketera/internal/platform/metrics"
	"ticketera/internal/platform/outbox"
	"ticketera/internal/platform/tracing"
	"go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc"

	"github.com/coreos/go-oidc/v3/oidc"
	"google.golang.org/grpc"
	"google.golang.org/grpc/health"
	"google.golang.org/grpc/health/grpc_health_v1"
)

func main() {
	logger.Init()
	defer tracing.Init(context.Background(), "monolito")()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// 1. Conectar a PostgreSQL
	pgDB, err := db.ConnectPostgres()
	if err != nil {
		slog.Error("Error conectando a PostgreSQL", "error", err)
		os.Exit(1)
	}
	defer pgDB.Close()
	slog.Info("Conectado a PostgreSQL")

	// 2. Arrancar worker del patrón Outbox en segundo plano
	kafkaBroker := os.Getenv("KAFKA_BROKERS")
	if kafkaBroker == "" {
		kafkaBroker = "kafka:9092"
	}
	go outbox.StartWorker(ctx, pgDB, kafkaBroker)

	// 2b. Avro: registra los esquemas (.avsc) en Schema Registry; los eventos se serializan al guardarlos en el Outbox
	registryURL := os.Getenv("SCHEMA_REGISTRY_URL")
	if registryURL == "" {
		registryURL = "http://schema-registry:8081"
	}
	codec := avro.New(registryURL)
	if err := codec.Registrar(ctx); err != nil {
		slog.Error("Error registrando esquemas Avro", "error", err)
		os.Exit(1)
	}
	events.Usar(codec)

	// 3. Configurar verificador JWT con Keycloak (OIDC)
	kcURL := os.Getenv("KEYCLOAK_URL")
	if kcURL == "" {
		kcURL = "http://keycloak:8080"
	}
	// OIDC_ISSUER es el emisor publico; las claves se siguen descargando por la red interna.
	issuer := os.Getenv("OIDC_ISSUER")
	discovery := ctx
	if issuer != "" {
		discovery = oidc.InsecureIssuerURLContext(ctx, issuer)
	}
	provider, err := oidc.NewProvider(discovery, kcURL+"/realms/ticketera")
	if err != nil {
		slog.Error("Error conectando con Keycloak", "error", err)
		os.Exit(1)
	}
	// SkipClientIDCheck y SkipIssuerCheck evitan conflictos entre localhost:8080 y keycloak:8080
	verifier := provider.Verifier(&oidc.Config{
		SkipClientIDCheck: true,
		SkipIssuerCheck: issuer == "",
	})

	// 4. Iniciar servidor gRPC con interceptor de autenticación y roles
	port := os.Getenv("GRPC_PORT")
	if port == "" {
		port = "50051"
	}
	lis, err := net.Listen("tcp", ":"+port)
	if err != nil {
		slog.Error("No se pudo abrir puerto gRPC", "error", err)
		os.Exit(1)
	}

	// Métricas RED en HTTP aparte (el puerto gRPC no sirve /metrics). El interceptor de métricas va primero
	// para medir también las llamadas rechazadas por autenticación.
	registry := metrics.NewRegistry()
	grpcServer := grpc.NewServer(
		grpc.StatsHandler(otelgrpc.NewServerHandler()),
		grpc.ChainUnaryInterceptor(tracing.AccessLog(), registry.UnaryServerInterceptor(), auth.UnaryAuthInterceptor(verifier)),
	)
	metricsAddr := os.Getenv("METRICS_ADDR")
	if metricsAddr == "" {
		metricsAddr = ":9091"
	}
	go func() {
		mux := http.NewServeMux()
		mux.Handle("/metrics", registry.Handler(pgDB))
		if err := http.ListenAndServe(metricsAddr, mux); err != nil {
			slog.Error("servidor de métricas detenido", "error", err)
		}
	}()

	// Health check estándar gRPC del monolito
	healthServer := health.NewServer()
	grpc_health_v1.RegisterHealthServer(grpcServer, healthServer)
	healthServer.SetServingStatus("", grpc_health_v1.HealthCheckResponse_SERVING)

	// Módulos de Aplicación (Catálogo, Inventario, Órdenes) y sus procesos en segundo plano
	aplicacion, err := bootstrap.Registrar(grpcServer, pgDB)
	if err != nil {
		slog.Error("No se pudo configurar la integración con Inventario", "error", err)
		os.Exit(1)
	}
	defer func() {
		if err := aplicacion.Close(); err != nil {
			slog.Error("cerrando cliente gRPC de Inventario", "error", err)
		}
	}()
	aplicacion.IniciarJobs(ctx, kafkaBroker, codec)

	slog.Info("Monolito gRPC iniciado correctamente", "port", port)
	if err := grpcServer.Serve(lis); err != nil {
		slog.Error("Error en servidor gRPC", "error", err)
	}
}
