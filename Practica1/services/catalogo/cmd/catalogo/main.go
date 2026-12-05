package main

import (
	"context"
	"flag"
	"log/slog"
	"net"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/health"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"

	pb "ticketera/catalogo/gen/catalogov1"
	"ticketera/catalogo/internal/auth"
	"ticketera/catalogo/internal/config"
	"ticketera/catalogo/internal/server"
	"ticketera/catalogo/internal/store"
)

func main() {
	healthcheck := flag.Bool("healthcheck", false, "consulta el health del servidor local y sale (lo usa Docker)")
	flag.Parse()

	cfg, err := config.Load()
	if err != nil {
		slog.Error("configuracion invalida", "error", err)
		os.Exit(1)
	}
	if *healthcheck {
		os.Exit(runHealthcheck(cfg.GRPCPort))
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pool, err := connectDB(ctx, cfg.DBURL)
	if err != nil {
		slog.Error("no se pudo conectar a PostgreSQL", "error", err)
		os.Exit(1)
	}
	defer pool.Close()

	validator := auth.NewValidator(auth.NewJWKS(cfg.JWKSURL), cfg.Issuer, cfg.Audience)
	grpcServer := grpc.NewServer(
		grpc.ChainUnaryInterceptor(auth.NewInterceptor(validator, auth.DefaultPermissions())),
	)
	pb.RegisterCatalogoServiceServer(grpcServer, server.New(store.New(pool)))
	hs := health.NewServer()
	healthpb.RegisterHealthServer(grpcServer, hs)

	lis, err := net.Listen("tcp", ":"+cfg.GRPCPort)
	if err != nil {
		slog.Error("no se pudo abrir el puerto", "error", err)
		os.Exit(1)
	}
	go func() {
		<-ctx.Done()
		slog.Info("apagando...")
		grpcServer.GracefulStop()
	}()

	slog.Info("Catalogo escuchando", "puerto", cfg.GRPCPort, "issuer", cfg.Issuer, "audiencia", cfg.Audience, "jwks", cfg.JWKSURL)
	if err := grpcServer.Serve(lis); err != nil {
		slog.Error("el servidor termino con error", "error", err)
		os.Exit(1)
	}
}

// connectDB reintenta unos segundos por si PostgreSQL aun esta arrancando.
func connectDB(ctx context.Context, url string) (*pgxpool.Pool, error) {
	var lastErr error
	for i := 0; i < 30; i++ {
		pool, err := pgxpool.New(ctx, url)
		if err == nil {
			if err = pool.Ping(ctx); err == nil {
				return pool, nil
			}
			pool.Close()
		}
		lastErr = err
		slog.Warn("PostgreSQL no disponible, reintentando", "error", err)
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(2 * time.Second):
		}
	}
	return nil, lastErr
}

func runHealthcheck(port string) int {
	conn, err := grpc.NewClient("127.0.0.1:"+port, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return 1
	}
	defer conn.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	resp, err := healthpb.NewHealthClient(conn).Check(ctx, &healthpb.HealthCheckRequest{})
	if err != nil || resp.GetStatus() != healthpb.HealthCheckResponse_SERVING {
		return 1
	}
	return 0
}
