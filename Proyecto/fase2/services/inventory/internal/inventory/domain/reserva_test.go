package domain

import (
	"errors"
	"testing"
	"time"
)

func TestNuevaReservaExpiraEn10Minutos(t *testing.T) {
	ahora := time.Date(2027, 1, 1, 10, 0, 0, 0, time.UTC)
	r, err := NuevaReserva("r1", "e1", "a1", "VIP", "u1", "", ahora)
	if err != nil {
		t.Fatal(err)
	}
	if r.ExpiraEn != ahora.Add(10*time.Minute) || r.Estado != ReservaActiva {
		t.Fatalf("reserva mal creada: %+v", r)
	}
	if r.Vencida(ahora.Add(9*time.Minute + 59*time.Second)) {
		t.Error("no debería estar vencida a los 9:59")
	}
	if !r.Vencida(ahora.Add(10 * time.Minute)) {
		t.Error("debería estar vencida a los 10:00")
	}
}

func TestNuevaReservaValida(t *testing.T) {
	if _, err := NuevaReserva("", "e", "a", "z", "u", "", time.Now()); !errors.Is(err, ErrDatosInvalidos) {
		t.Fatalf("esperaba ErrDatosInvalidos, got %v", err)
	}
}

func TestTransicionesSoloDesdeActiva(t *testing.T) {
	nueva := func() Reserva {
		r, _ := NuevaReserva("r", "e", "a", "z", "u", "", time.Now())
		return r
	}
	r := nueva()
	if err := r.Confirmar(); err != nil || r.Estado != ReservaConfirmada {
		t.Fatalf("confirmar: %v %v", err, r.Estado)
	}
	if err := r.Liberar(); !errors.Is(err, ErrReservaNoActiva) {
		t.Error("una reserva confirmada no se puede liberar")
	}
	if err := r.Expirar(); !errors.Is(err, ErrReservaNoActiva) {
		t.Error("una reserva confirmada no se puede expirar")
	}
	r2 := nueva()
	if err := r2.Liberar(); err != nil || r2.Estado != ReservaLiberada {
		t.Fatal("liberar falló")
	}
	if err := r2.Confirmar(); !errors.Is(err, ErrReservaNoActiva) {
		t.Error("una reserva liberada no se puede confirmar")
	}
}
