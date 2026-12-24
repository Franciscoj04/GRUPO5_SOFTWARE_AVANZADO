package app

import (
	"context"
	"errors"
	"testing"

	"ticketera/internal/orders/domain"
)

func ordenPendiente(t *testing.T, metodo string) (*Service, *fake, domain.Orden) {
	t.Helper()
	svc, f := montar(t)
	o, err := svc.CrearOrden(context.Background(), CrearOrdenCmd{ReservaID: rid, CompradorID: "u1", MetodoPago: metodo})
	if err != nil {
		t.Fatal(err)
	}
	return svc, f, o
}

func estado(f *fake, id string) domain.EstadoOrden { return f.ordenes[id].Estado }

func TestSagaCaminoFeliz(t *testing.T) {
	svc, f, o := ordenPendiente(t, "")
	ctx := context.Background()

	if err := svc.OnPagoAprobado(ctx, PagoAprobado{OrdenID: o.ID}); err != nil {
		t.Fatal(err)
	}
	if estado(f, o.ID) != domain.OrdenPagada || len(f.confirmadas) != 1 || f.confirmadas[0] != rid {
		t.Fatalf("esperaba PAGADA y reserva confirmada: %v %v", estado(f, o.ID), f.confirmadas)
	}
	if err := svc.OnBoletoEmitido(ctx, BoletoEmitido{OrdenID: o.ID, CodigoQR: "QR-1"}); err != nil {
		t.Fatal(err)
	}
	if got := f.ordenes[o.ID]; got.Estado != domain.OrdenCompletada || got.CodigoQR != "QR-1" {
		t.Fatalf("esperaba COMPLETADA con QR: %+v", got)
	}
}

func TestSagaCompensacionPagoRechazado(t *testing.T) {
	svc, f, o := ordenPendiente(t, domain.PagoFondosInsuficientes)
	if err := svc.OnPagoRechazado(context.Background(), PagoRechazado{OrdenID: o.ID, Motivo: "FONDOS_INSUFICIENTES"}); err != nil {
		t.Fatal(err)
	}
	got := f.ordenes[o.ID]
	if got.Estado != domain.OrdenCancelada || got.MotivoCancelacion != "PAGO_RECHAZADO:FONDOS_INSUFICIENTES" {
		t.Fatalf("orden: %+v", got)
	}
	if len(f.liberadas) != 1 || f.liberadas[0] != rid {
		t.Fatalf("la compensación debe liberar la reserva: %v", f.liberadas)
	}
	if len(f.confirmadas) != 0 {
		t.Error("no debe confirmarse ninguna reserva")
	}
}

func TestSagaEventosDuplicadosSonIdempotentes(t *testing.T) {
	svc, f, o := ordenPendiente(t, "")
	ctx := context.Background()
	for i := 0; i < 3; i++ {
		if err := svc.OnPagoAprobado(ctx, PagoAprobado{OrdenID: o.ID}); err != nil {
			t.Fatal(err)
		}
	}
	for i := 0; i < 3; i++ {
		if err := svc.OnBoletoEmitido(ctx, BoletoEmitido{OrdenID: o.ID, CodigoQR: "QR-1"}); err != nil {
			t.Fatal(err)
		}
	}
	if estado(f, o.ID) != domain.OrdenCompletada {
		t.Fatal("estado final incorrecto")
	}
	if len(f.confirmadas) != 1 {
		t.Errorf("la reserva debe confirmarse una sola vez, got %d", len(f.confirmadas))
	}

	// rechazo duplicado
	svc2, f2, o2 := ordenPendiente(t, "")
	for i := 0; i < 3; i++ {
		if err := svc2.OnPagoRechazado(ctx, PagoRechazado{OrdenID: o2.ID, Motivo: "TARJETA_RECHAZADA"}); err != nil {
			t.Fatal(err)
		}
	}
	if len(f2.liberadas) != 1 {
		t.Errorf("la reserva debe liberarse una sola vez, got %d", len(f2.liberadas))
	}
}

func TestSagaBoletoAntesDelPagoEsReintentable(t *testing.T) {
	svc, f, o := ordenPendiente(t, "")
	err := svc.OnBoletoEmitido(context.Background(), BoletoEmitido{OrdenID: o.ID, CodigoQR: "QR"})
	if !errors.Is(err, domain.ErrOrdenNoPagadaAun) {
		t.Fatalf("esperaba ErrOrdenNoPagadaAun, got %v", err)
	}
	if estado(f, o.ID) != domain.OrdenPendientePago {
		t.Error("la orden no debe cambiar")
	}
}

func TestSagaReservaExpiradaCancelaOrdenPendiente(t *testing.T) {
	svc, f, o := ordenPendiente(t, "")
	ctx := context.Background()
	if err := svc.OnReservaExpirada(ctx, ReservaExpirada{ReservaID: rid}); err != nil {
		t.Fatal(err)
	}
	if got := f.ordenes[o.ID]; got.Estado != domain.OrdenCancelada || got.MotivoCancelacion != "RESERVA_EXPIRADA" {
		t.Fatalf("orden: %+v", got)
	}
	if len(f.liberadas) != 0 {
		t.Error("Inventario ya liberó el asiento; Órdenes no debe liberarlo otra vez")
	}
	// reserva sin orden: sin error
	if err := svc.OnReservaExpirada(ctx, ReservaExpirada{ReservaID: "otra"}); err != nil {
		t.Fatal(err)
	}
}

func TestSagaReservaExpiradaNoTocaOrdenPagada(t *testing.T) {
	svc, f, o := ordenPendiente(t, "")
	ctx := context.Background()
	_ = svc.OnPagoAprobado(ctx, PagoAprobado{OrdenID: o.ID})
	if err := svc.OnReservaExpirada(ctx, ReservaExpirada{ReservaID: rid}); err != nil {
		t.Fatal(err)
	}
	if estado(f, o.ID) != domain.OrdenPagada {
		t.Fatal("una orden pagada no se cancela por expiración")
	}
}

func TestSagaPagoAprobadoTrasPerderLaReserva(t *testing.T) {
	svc, f, o := ordenPendiente(t, "")
	f.errConfirmar = domain.ErrReservaNoVigente
	if err := svc.OnPagoAprobado(context.Background(), PagoAprobado{OrdenID: o.ID}); err != nil {
		t.Fatal(err)
	}
	got := f.ordenes[o.ID]
	if got.Estado != domain.OrdenCancelada || got.MotivoCancelacion != "RESERVA_PERDIDA_TRAS_PAGO" {
		t.Fatalf("orden: %+v", got)
	}
}

func TestSagaPagoAprobadoDeOrdenCanceladaNoLaResucita(t *testing.T) {
	svc, f, o := ordenPendiente(t, "")
	ctx := context.Background()
	_ = svc.OnReservaExpirada(ctx, ReservaExpirada{ReservaID: rid})
	if err := svc.OnPagoAprobado(ctx, PagoAprobado{OrdenID: o.ID}); err != nil {
		t.Fatal(err)
	}
	if estado(f, o.ID) != domain.OrdenCancelada || len(f.confirmadas) != 0 {
		t.Fatal("una orden cancelada no debe confirmarse")
	}
}

func TestSagaOrdenInexistenteEsPermanente(t *testing.T) {
	svc, _ := montar(t)
	err := svc.OnPagoAprobado(context.Background(), PagoAprobado{OrdenID: "no-existe"})
	if !errors.Is(err, domain.ErrOrdenNoEncontrada) {
		t.Fatalf("got %v", err)
	}
}
