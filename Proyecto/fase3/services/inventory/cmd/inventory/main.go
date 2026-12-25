package main

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"google.golang.org/grpc"
	"google.golang.org/grpc/health"
	"google.golang.org/grpc/health/grpc_health_v1"

	"ticketera/gen/ticketerav1"
	invgrpc "ticketera/internal/inventory/adapters/grpc"
	invjob "ticketera/internal/inventory/adapters/job"
	invpg "ticketera/internal/inventory/adapters/postgres"
	invapp "ticketera/internal/inventory/app"
	"ticketera/internal/platform/auth"
	"ticketera/internal/platform/avro"
	"ticketera/internal/platform/db"
	"ticketera/internal/platform/events"
	"ticketera/internal/platform/logger"
	"ticketera/internal/platform/metrics"
	"ticketera/internal/platform/migrate"
	"ticketera/internal/platform/outbox"
	"ticketera/internal/platform/tracing"
	"go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc"
)

type publicInventoryServer struct {
	ticketerav1.UnimplementedTicketeraServiceServer
	handler *invgrpc.Handler
}

func (s *publicInventoryServer) ObtenerDisponibilidad(ctx context.Context, req *ticketerav1.ObtenerDisponibilidadRequest) (*ticketerav1.ObtenerDisponibilidadResponse, error) {
	return s.handler.ObtenerDisponibilidad(ctx, req)
}

func (s *publicInventoryServer) ReservarAsiento(ctx context.Context, req *ticketerav1.ReservarAsientoRequest) (*ticketerav1.ReservarAsientoResponse, error) {
	return s.handler.ReservarAsiento(ctx, req)
}

func main() {
	logger.Init()
	defer tracing.Init(context.Background(), "inventory")()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pgDB, err := db.ConnectPostgres()
	if err != nil {
		slog.Error("conectando a PostgreSQL de Inventario", "error", err)
		os.Exit(1)
	}
	defer pgDB.Close()
	if err := migrate.Apply(ctx, pgDB, envOr("MIGRATIONS_DIR", "migrations")); err != nil {
		slog.Error("aplicando migraciones de Inventario", "error", err)
		os.Exit(1)
	}

	kafkaBroker := envOr("KAFKA_BROKERS", "kafka:9092")
	registryURL := envOr("SCHEMA_REGISTRY_URL", "http://schema-registry:8081")
	codec := avro.New(registryURL)
	if err := codec.Registrar(ctx); err != nil {
		slog.Error("registrando esquemas Avro de Inventario", "error", err)
		os.Exit(1)
	}
	events.Usar(codec)
	go outbox.StartWorker(ctx, pgDB, kafkaBroker)

	kcURL := envOr("KEYCLOAK_URL", "http://keycloak:8080")
	// OIDC_ISSUER es el emisor publico; las claves se siguen descargando por la red interna.
	issuer := os.Getenv("OIDC_ISSUER")
	discovery := ctx
	if issuer != "" {
		discovery = oidc.InsecureIssuerURLContext(ctx, issuer)
	}
	provider, err := oidc.NewProvider(discovery, kcURL+"/realms/ticketera")
	if err != nil {
		slog.Error("conectando con Keycloak", "error", err)
		os.Exit(1)
	}
	verifier := provider.Verifier(&oidc.Config{SkipClientIDCheck: true, SkipIssuerCheck: issuer == ""})

	svc := invapp.NewService(invpg.NewLectura(pgDB), invpg.NewUnitOfWork(pgDB))
	go invjob.Expirador(ctx, svc, 5*time.Second)

	grpcPort := envOr("GRPC_PORT", "50052")
	listener, err := net.Listen("tcp", ":"+grpcPort)
	if err != nil {
		slog.Error("abriendo puerto gRPC de Inventario", "error", err)
		os.Exit(1)
	}
	registry := metrics.NewRegistry()
	server := grpc.NewServer(
		grpc.StatsHandler(otelgrpc.NewServerHandler()),
		grpc.ChainUnaryInterceptor(tracing.AccessLog(), 
			registry.UnaryServerInterceptor(),
			authRouter(verifier, os.Getenv("INVENTORY_INTERNAL_TOKEN")),
		),
	)
	ticketerav1.RegisterTicketeraServiceServer(server, &publicInventoryServer{handler: invgrpc.NewHandler(svc)})
	ticketerav1.RegisterInventoryServiceServer(server, invgrpc.NewInternalHandler(svc))
	healthServer := health.NewServer()
	grpc_health_v1.RegisterHealthServer(server, healthServer)
	healthServer.SetServingStatus("", grpc_health_v1.HealthCheckResponse_SERVING)

	metricsAddr := envOr("METRICS_ADDR", ":9090")
	metricsServer := &http.Server{Addr: metricsAddr, Handler: registry.ServeHTTP(pgDB), ReadHeaderTimeout: 5 * time.Second}
	go func() {
		if err := metricsServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			slog.Error("servidor de métricas", "error", err)
			stop()
		}
	}()
	go func() {
		<-ctx.Done()
		server.GracefulStop()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := metricsServer.Shutdown(shutdownCtx); err != nil {
			slog.Error("cerrando servidor de métricas", "error", err)
		}
	}()

	slog.Info("servicio gRPC de Inventario iniciado", "port", grpcPort, "metrics", metricsAddr)
	if err := server.Serve(listener); err != nil && !errors.Is(err, grpc.ErrServerStopped) {
		slog.Error("servidor gRPC de Inventario", "error", err)
		os.Exit(1)
	}
}

func envOr(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

func authRouter(verifier *oidc.IDTokenVerifier, internalToken string) grpc.UnaryServerInterceptor {
	publicAuth := auth.UnaryAuthInterceptor(verifier)
	internalAuth := invgrpc.InternalTokenInterceptor(internalToken)
	return func(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
		if strings.HasPrefix(info.FullMethod, "/ticketera.InventoryService/") {
			return internalAuth(ctx, req, info, handler)
		}
		return publicAuth(ctx, req, info, handler)
	}
}
