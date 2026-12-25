package main

import (
	"context"
	"log/slog"
	"net"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"
)

type config struct {
	port           string
	appEnv         string
	logLevel       string
	serviceToken   string
	forceUnhealthy bool
}

func env(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func loadConfig() config {
	return config{
		port:           env("GRPC_PORT", "50051"),
		appEnv:         env("APP_ENV", "local"),
		logLevel:       env("LOG_LEVEL", "info"),
		serviceToken:   os.Getenv("SERVICE_TOKEN"),
		forceUnhealthy: strings.EqualFold(os.Getenv("FORCE_UNHEALTHY"), "true"),
	}
}

func main() {
	cfg := loadConfig()

	var level slog.Level
	if err := level.UnmarshalText([]byte(cfg.logLevel)); err != nil {
		level = slog.LevelInfo
	}
	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: level})))

	lis, err := net.Listen("tcp", ":"+cfg.port)
	if err != nil {
		slog.Error("no se pudo abrir el puerto", "error", err)
		os.Exit(1)
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	server, hs := newServer(cfg.forceUnhealthy)
	errCh := make(chan error, 1)
	go func() { errCh <- server.Serve(lis) }()

	slog.Info("catalogo iniciado", "puerto", cfg.port, "env", cfg.appEnv,
		"token_configurado", cfg.serviceToken != "", "force_unhealthy", cfg.forceUnhealthy)

	select {
	case err := <-errCh:
		slog.Error("el servidor falló", "error", err)
		os.Exit(1)
	case <-ctx.Done():
	}

	slog.Info("apagando")
	hs.Shutdown()
	done := make(chan struct{})
	go func() {
		server.GracefulStop()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		server.Stop()
	}
}
