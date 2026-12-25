package main

import (
	"context"
	"errors"
	"log/slog"
	"math/rand/v2"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/google/uuid"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	inventariov1 "ticketera-ordenes/gen/inventariov1"
	"go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"google.golang.org/grpc"
	grpccodes "google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type config struct {
	port         string
	metricsPort  string
	faultEnabled bool
	latency      time.Duration
	errorRate    float64
}

type reservation struct {
	orderID string
	id      string
}

type server struct {
	inventariov1.UnimplementedInventarioServiceServer
	config       config
	mu           sync.Mutex
	bySeat       map[string]reservation
	ready        atomic.Bool
}

func env(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

func loadConfig() (config, error) {
	latencyMS, err := strconv.Atoi(env("FAULT_LATENCY_MS", "0"))
	if err != nil || latencyMS < 0 {
		return config{}, errors.New("FAULT_LATENCY_MS debe ser un entero no negativo")
	}
	errorRate, err := strconv.ParseFloat(env("FAULT_ERROR_RATE", "0"), 64)
	if err != nil || errorRate < 0 || errorRate > 1 {
		return config{}, errors.New("FAULT_ERROR_RATE debe estar entre 0 y 1")
	}
	return config{
		port:         env("GRPC_PORT", "50051"),
		metricsPort:  env("HTTP_PORT", "8082"),
		faultEnabled: strings.EqualFold(env("FAULT_ENABLED", "false"), "true"),
		latency:      time.Duration(latencyMS) * time.Millisecond,
		errorRate:    errorRate,
	}, nil
}

func (s *server) ReservarAsiento(ctx context.Context, request *inventariov1.ReservarAsientoRequest) (*inventariov1.ReservarAsientoResponse, error) {
	ctx, span := otel.Tracer(serviceName).Start(ctx, "inventario.reservar_asiento")
	defer span.End()
	span.SetAttributes(attribute.String("rpc.method", "ReservarAsiento"))

	if strings.TrimSpace(request.GetOrdenId()) == "" || strings.TrimSpace(request.GetAsiento()) == "" {
		err := status.Error(grpccodes.InvalidArgument, "orden_id y asiento son requeridos")
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
		return nil, err
	}

	if s.config.faultEnabled {
		if s.config.latency > 0 {
			slog.WarnContext(ctx, "falla controlada: latencia artificial", "latencia_ms", s.config.latency.Milliseconds())
			timer := time.NewTimer(s.config.latency)
			defer timer.Stop()
			select {
			case <-ctx.Done():
				span.RecordError(ctx.Err())
				span.SetStatus(codes.Error, ctx.Err().Error())
				return nil, status.FromContextError(ctx.Err()).Err()
			case <-timer.C:
			}
		}
		if rand.Float64() < s.config.errorRate {
			reservas.WithLabelValues("error").Inc()
			err := status.Error(grpccodes.Unavailable, "falla controlada: error inyectado en Inventario")
			span.RecordError(err)
			span.SetStatus(codes.Error, err.Error())
			slog.ErrorContext(ctx, "reserva fallida por error inyectado", "asiento", request.GetAsiento())
			return nil, err
		}
	}

	seat := strings.TrimSpace(request.GetAsiento())
	orderID := strings.TrimSpace(request.GetOrdenId())
	s.mu.Lock()
	current, found := s.bySeat[seat]
	if found && current.orderID != orderID {
		s.mu.Unlock()
		reservas.WithLabelValues("rejected").Inc()
		span.SetAttributes(attribute.String("reservation.result", "unavailable"))
		slog.InfoContext(ctx, "asiento no disponible", "asiento", seat, "ordenId", orderID)
		return &inventariov1.ReservarAsientoResponse{Reservado: false}, nil
	}
	if !found {
		current = reservation{orderID: orderID, id: uuid.NewString()}
		s.bySeat[seat] = current
	}
	s.mu.Unlock()

	reservas.WithLabelValues("reserved").Inc()
	span.SetAttributes(attribute.String("reservation.result", "reserved"))
	slog.InfoContext(ctx, "asiento reservado", "asiento", seat, "ordenId", orderID, "reservaId", current.id)
	return &inventariov1.ReservarAsientoResponse{Reservado: true, ReservaId: current.id}, nil
}

func main() {
	slog.SetDefault(newLogger(os.Stdout))
	config, err := loadConfig()
	if err != nil {
		slog.Error("configuración inválida", "causa", err.Error())
		os.Exit(1)
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	shutdownTracing, err := initTracing(ctx)
	if err != nil {
		slog.Error("no se pudo iniciar el tracing", "causa", err.Error())
		os.Exit(1)
	}
	initMetrics()

	grpcListener, err := net.Listen("tcp", ":"+config.port)
	if err != nil {
		slog.Error("no se pudo abrir el puerto gRPC", "causa", err.Error())
		os.Exit(1)
	}
	service := &server{config: config, bySeat: make(map[string]reservation)}
	grpcServer := grpc.NewServer(
		grpc.StatsHandler(otelgrpc.NewServerHandler()),
		grpc.UnaryInterceptor(redInterceptor),
	)
	inventariov1.RegisterInventarioServiceServer(grpcServer, service)

	mux := http.NewServeMux()
	mux.Handle("GET /metrics", promhttp.Handler())
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	mux.HandleFunc("GET /readyz", func(w http.ResponseWriter, _ *http.Request) {
		if !service.ready.Load() {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusOK)
	})
	httpServer := &http.Server{Addr: ":" + config.metricsPort, Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	service.ready.Store(true)
	go func() {
		if serveErr := grpcServer.Serve(grpcListener); serveErr != nil && ctx.Err() == nil {
			slog.Error("servidor gRPC terminó", "causa", serveErr.Error())
			stop()
		}
	}()
	go func() {
		if serveErr := httpServer.ListenAndServe(); serveErr != nil && !errors.Is(serveErr, http.ErrServerClosed) {
			slog.Error("servidor HTTP terminó", "causa", serveErr.Error())
			stop()
		}
	}()
	slog.Info("inventario listo", "grpc_port", config.port, "http_port", config.metricsPort)

	<-ctx.Done()
	service.ready.Store(false)
	shutdownContext, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := httpServer.Shutdown(shutdownContext); err != nil {
		slog.Warn("cierre HTTP incompleto", "causa", err.Error())
	}
	stopped := make(chan struct{})
	go func() {
		grpcServer.GracefulStop()
		close(stopped)
	}()
	select {
	case <-stopped:
	case <-shutdownContext.Done():
		grpcServer.Stop()
	}
	if err := shutdownTracing(shutdownContext); err != nil {
		slog.Warn("cierre de OpenTelemetry incompleto", "causa", err.Error())
	}
}
