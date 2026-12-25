package app

import (
	"context"
	"errors"
	"testing"

	"ticketera/internal/notifications/domain"
)

func TestValidarBoletoSoloAdmiteUnaVez(t *testing.T) {
	m := nuevaMemoria()
	svc := NewService(m, "secreto")
	ctx := context.Background()
	if err := svc.OnOrdenCreada(ctx, orden()); err != nil {
		t.Fatal(err)
	}
	if err := svc.OnPagoAprobado(ctx, domain.PagoAprobado{OrdenID: "orden-1"}); err != nil {
		t.Fatal(err)
	}
	qr, err := svc.contenidoQR(m.ordenes["orden-1"])
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.ValidarBoleto(ctx, qr, "staff-1"); err != nil {
		t.Fatalf("primer escaneo: %v", err)
	}
	if _, err := svc.ValidarBoleto(ctx, qr, "staff-1"); !errors.Is(err, domain.ErrBoletoYaUsado) {
		t.Fatalf("segundo escaneo: %v", err)
	}
	if _, err := NewService(m, "otro").ValidarBoleto(ctx, qr, "staff-1"); !errors.Is(err, domain.ErrDatosInvalidos) {
		t.Fatalf("firma falsa: %v", err)
	}
}
