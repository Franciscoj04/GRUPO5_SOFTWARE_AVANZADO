package domain

import (
	"errors"
	"testing"
	"time"
)

func nueva(t *testing.T) Orden {
	t.Helper()
	o, err := NuevaOrden("o1", "r1", "e1", "a1", "u1", 12000, "GTQ", PagoTarjetaOK, "", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	return o
}

func TestFlujoFelizDeEstados(t *testing.T) {
	o := nueva(t)
	if o.Estado != OrdenPendientePago {
		t.Fatal("estado inicial PENDIENTE_PAGO")
	}
	if err := o.MarcarPagada(); err != nil {
		t.Fatal(err)
	}
	if err := o.Completar("QR-123"); err != nil || o.Estado != OrdenCompletada || o.CodigoQR != "QR-123" {
		t.Fatalf("completar: %v %+v", err, o)
	}
}

func TestCompensacionCancela(t *testing.T) {
	o := nueva(t)
	if err := o.Cancelar("FONDOS_INSUFICIENTES"); err != nil || o.Estado != OrdenCancelada {
		t.Fatal("cancelar falló")
	}
	if err := o.MarcarPagada(); !errors.Is(err, ErrTransicionInvalida) {
		t.Error("una orden cancelada no puede pagarse")
	}
}

func TestTransicionesInvalidas(t *testing.T) {
	o := nueva(t)
	if err := o.Completar("QR"); !errors.Is(err, ErrTransicionInvalida) {
		t.Error("no se completa sin pagar")
	}
	_ = o.MarcarPagada()
	if err := o.Cancelar("x"); !errors.Is(err, ErrTransicionInvalida) {
		t.Error("una orden pagada no se cancela")
	}
	if err := o.Completar(""); !errors.Is(err, ErrTransicionInvalida) {
		t.Error("el QR es obligatorio")
	}
}

func TestNuevaOrdenValida(t *testing.T) {
	if _, err := NuevaOrden("o", "r", "e", "a", "u", 0, "GTQ", PagoTarjetaOK, "", time.Now()); !errors.Is(err, ErrDatosInvalidos) {
		t.Error("monto 0 inválido")
	}
	if _, err := NuevaOrden("o", "r", "e", "a", "u", 100, "GTQ", "BITCOIN", "", time.Now()); !errors.Is(err, ErrMetodoPagoInvalido) {
		t.Error("método inválido")
	}
}
