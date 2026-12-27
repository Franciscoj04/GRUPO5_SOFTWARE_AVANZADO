package main

import (
	"context"
	"testing"

	"catalogo/pb"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestObtenerBoleto(t *testing.T) {
	res, err := newCatalogo().ObtenerBoleto(context.Background(), &pb.ObtenerBoletoRequest{Id: "B-001"})
	if err != nil {
		t.Fatalf("error inesperado: %v", err)
	}
	if res.GetBoleto().GetPrecioCentavos() != 25000 {
		t.Fatalf("precio = %d, se esperaba 25000", res.GetBoleto().GetPrecioCentavos())
	}
}

func TestObtenerBoletoErrores(t *testing.T) {
	casos := map[string]codes.Code{"": codes.InvalidArgument, "NO-EXISTE": codes.NotFound}
	for id, esperado := range casos {
		_, err := newCatalogo().ObtenerBoleto(context.Background(), &pb.ObtenerBoletoRequest{Id: id})
		if status.Code(err) != esperado {
			t.Errorf("id %q: código %v, se esperaba %v", id, status.Code(err), esperado)
		}
	}
}

func TestListarBoletos(t *testing.T) {
	res, err := newCatalogo().ListarBoletos(context.Background(), &pb.ListarBoletosRequest{})
	if err != nil || len(res.GetBoletos()) != 2 {
		t.Fatalf("se esperaban 2 boletos, res=%v err=%v", res, err)
	}
}

func TestLoadConfig(t *testing.T) {
	t.Setenv("GRPC_PORT", "6000")
	t.Setenv("FORCE_UNHEALTHY", "true")
	cfg := loadConfig()
	if cfg.port != "6000" || !cfg.forceUnhealthy {
		t.Fatalf("configuración incorrecta: puerto=%s unhealthy=%v", cfg.port, cfg.forceUnhealthy)
	}
}
