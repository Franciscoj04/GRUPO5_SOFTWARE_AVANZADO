//go:build integration

package main

import (
	"context"
	"net"
	"testing"
	"time"

	"catalogo/pb"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
)

func conectar(t *testing.T, forceUnhealthy bool) *grpc.ClientConn {
	t.Helper()
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	server, _ := newServer(forceUnhealthy)
	go func() { _ = server.Serve(lis) }()
	t.Cleanup(server.Stop)

	conn, err := grpc.NewClient(lis.Addr().String(), grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	return conn
}

func TestIntegracionRPCyHealth(t *testing.T) {
	conn := conectar(t, false)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	for _, name := range []string{"", serviceName} {
		res, err := healthpb.NewHealthClient(conn).Check(ctx, &healthpb.HealthCheckRequest{Service: name})
		if err != nil || res.GetStatus() != healthpb.HealthCheckResponse_SERVING {
			t.Fatalf("health %q: res=%v err=%v", name, res, err)
		}
	}

	res, err := pb.NewCatalogoServiceClient(conn).ObtenerBoleto(ctx, &pb.ObtenerBoletoRequest{Id: "B-002"})
	if err != nil || res.GetBoleto().GetId() != "B-002" {
		t.Fatalf("rpc: res=%v err=%v", res, err)
	}
}

func TestIntegracionForceUnhealthy(t *testing.T) {
	conn := conectar(t, true)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	res, err := healthpb.NewHealthClient(conn).Check(ctx, &healthpb.HealthCheckRequest{})
	if err != nil || res.GetStatus() != healthpb.HealthCheckResponse_NOT_SERVING {
		t.Fatalf("se esperaba NOT_SERVING: res=%v err=%v", res, err)
	}
}
