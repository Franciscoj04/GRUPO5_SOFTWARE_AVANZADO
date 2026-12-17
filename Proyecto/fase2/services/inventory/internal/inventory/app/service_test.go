package app

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"ticketera/internal/inventory/domain"
	"ticketera/internal/shared/kernel"
)

// memoria implementa Lectura y UnitOfWork en memoria (un mutex simula la serialización de Postgres).
type memoria struct {
	mu                sync.Mutex
	asientos          map[string]*domain.Asiento
	reservas          map[string]*domain.Reserva
	eventos           []kernel.Event
	duplicarEnBloqueo bool
}

func nuevaMemoria() *memoria {
	return &memoria{asientos: map[string]*domain.Asiento{}, reservas: map[string]*domain.Reserva{}}
}

func (m *memoria) agregarAsiento(id, evento string) {
	m.asientos[id] = &domain.Asiento{ID: id, EventoID: evento, ZonaID: "VIP", Fila: "A", Numero: 1, Estado: domain.AsientoLibre}
}

func (m *memoria) Disponibilidad(context.Context, string, string, bool) ([]domain.ResumenZona, []domain.Asiento, error) {
	return []domain.ResumenZona{{ZonaID: "VIP"}}, nil, nil
}
func (m *memoria) ObtenerReserva(_ context.Context, id string) (domain.Reserva, error) {
	if r, ok := m.reservas[id]; ok {
		return *r, nil
	}
	return domain.Reserva{}, domain.ErrReservaNoEncontrada
}
func (m *memoria) Ejecutar(_ context.Context, fn func(Tx) error) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	return fn(m)
}

func (m *memoria) ReservaPorClave(_ context.Context, comprador, clave string) (domain.Reserva, error) {
	for _, r := range m.reservas {
		if r.CompradorID == comprador && r.IdempotencyKey == clave {
			return *r, nil
		}
	}
	return domain.Reserva{}, domain.ErrReservaNoEncontrada
}
func (m *memoria) BloquearAsiento(_ context.Context, evento, id string) (string, error) {
	a, ok := m.asientos[id]
	if !ok || a.EventoID != evento {
		return "", domain.ErrAsientoNoEncontrado
	}
	if m.duplicarEnBloqueo {
		m.duplicarEnBloqueo = false
		r, _ := domain.NuevaReserva("33333333-3333-4333-8333-333333333333", evento, id, a.ZonaID,
			"u1", "same-key", time.Now())
		m.reservas[r.ID] = &r
		a.Estado = domain.AsientoReservado
		m.eventos = append(m.eventos, domain.ReservaCreada{
			Metadata:  kernel.NuevaMetadata(context.Background(), time.Now()),
			ReservaID: r.ID, EventoID: r.EventoID, AsientoID: r.AsientoID,
			CompradorID: r.CompradorID, ExpiraEn: r.ExpiraEn,
		})
		return "", domain.ErrAsientoNoDisponible
	}
	if a.Estado != domain.AsientoLibre {
		return "", domain.ErrAsientoNoDisponible
	}
	a.Estado = domain.AsientoReservado
	return a.ZonaID, nil
}
func (m *memoria) GuardarReserva(_ context.Context, r domain.Reserva) error {
	m.reservas[r.ID] = &r
	return nil
}
func (m *memoria) ReservaParaActualizar(_ context.Context, id string) (domain.Reserva, error) {
	return m.ObtenerReserva(nil, id)
}
func (m *memoria) ActualizarReserva(_ context.Context, r domain.Reserva) error {
	m.reservas[r.ID] = &r
	return nil
}
func (m *memoria) CambiarEstadoAsiento(_ context.Context, id string, e domain.EstadoAsiento) error {
	m.asientos[id].Estado = e
	return nil
}
func (m *memoria) ReservasVencidas(_ context.Context, ahora time.Time, limite int) ([]domain.Reserva, error) {
	var out []domain.Reserva
	for _, r := range m.reservas {
		if r.Estado == domain.ReservaActiva && !ahora.Before(r.ExpiraEn) && len(out) < limite {
			out = append(out, *r)
		}
	}
	return out, nil
}
func (m *memoria) Publicar(_ context.Context, e kernel.Event) error {
	m.eventos = append(m.eventos, e)
	return nil
}

const (
	ev  = "11111111-1111-4111-8111-111111111111"
	as1 = "22222222-2222-4222-8222-222222222222"
)

func nuevoServicio(t *testing.T) (*Service, *memoria, *time.Time) {
	t.Helper()
	m := nuevaMemoria()
	m.agregarAsiento(as1, ev)
	reloj := time.Date(2027, 1, 1, 10, 0, 0, 0, time.UTC)
	return NewService(m, m).ConReloj(func() time.Time { return reloj }), m, &reloj
}

func TestReservarPublicaReservaCreada(t *testing.T) {
	svc, m, _ := nuevoServicio(t)
	r, err := svc.ReservarAsiento(context.Background(), ReservarCmd{EventoID: ev, AsientoID: as1, CompradorID: "u1"})
	if err != nil {
		t.Fatal(err)
	}
	if m.asientos[as1].Estado != domain.AsientoReservado {
		t.Error("el asiento debe quedar RESERVADO")
	}
	if len(m.eventos) != 1 || m.eventos[0].Topic() != "ReservaCreada" || m.eventos[0].Key() != as1 {
		t.Fatalf("evento esperado ReservaCreada, got %+v", m.eventos)
	}
	if r.ZonaID != "VIP" {
		t.Error("la reserva debe conocer la zona")
	}
}

func TestSegundaReservaDelMismoAsientoFalla(t *testing.T) {
	svc, m, _ := nuevoServicio(t)
	ctx := context.Background()
	if _, err := svc.ReservarAsiento(ctx, ReservarCmd{EventoID: ev, AsientoID: as1, CompradorID: "u1"}); err != nil {
		t.Fatal(err)
	}
	_, err := svc.ReservarAsiento(ctx, ReservarCmd{EventoID: ev, AsientoID: as1, CompradorID: "u2"})
	if !errors.Is(err, domain.ErrAsientoNoDisponible) {
		t.Fatalf("esperaba ErrAsientoNoDisponible, got %v", err)
	}
	if len(m.eventos) != 1 {
		t.Error("el intento fallido no debe publicar eventos")
	}
}

func TestReservarIdempotente(t *testing.T) {
	svc, m, _ := nuevoServicio(t)
	ctx := context.Background()
	cmd := ReservarCmd{EventoID: ev, AsientoID: as1, CompradorID: "u1", IdempotencyKey: "k1"}
	r1, _ := svc.ReservarAsiento(ctx, cmd)
	r2, err := svc.ReservarAsiento(ctx, cmd)
	if err != nil || r1.ID != r2.ID {
		t.Fatalf("el reintento debe devolver la misma reserva: %v %v %v", r1.ID, r2.ID, err)
	}
	if len(m.eventos) != 1 {
		t.Error("el reintento no debe duplicar eventos")
	}
}

func TestReservarRecuperaResultadoDeReintentoConcurrente(t *testing.T) {
	svc, m, _ := nuevoServicio(t)
	m.duplicarEnBloqueo = true
	r, err := svc.ReservarAsiento(context.Background(), ReservarCmd{
		EventoID: ev, AsientoID: as1, CompradorID: "u1", IdempotencyKey: "same-key",
	})
	if err != nil {
		t.Fatal(err)
	}
	if r.ID != "33333333-3333-4333-8333-333333333333" {
		t.Fatalf("reintento concurrente debe devolver reserva existente, got %s", r.ID)
	}
	if len(m.eventos) != 1 {
		t.Fatalf("no debe duplicarse ReservaCreada, got %d eventos", len(m.eventos))
	}
}

func TestReservarValidaEntrada(t *testing.T) {
	svc, _, _ := nuevoServicio(t)
	_, err := svc.ReservarAsiento(context.Background(), ReservarCmd{EventoID: "no-uuid", AsientoID: as1, CompradorID: "u1"})
	if !errors.Is(err, domain.ErrDatosInvalidos) {
		t.Fatalf("got %v", err)
	}
}

func TestExpirarLiberaYPublica(t *testing.T) {
	svc, m, reloj := nuevoServicio(t)
	ctx := context.Background()
	r, _ := svc.ReservarAsiento(ctx, ReservarCmd{EventoID: ev, AsientoID: as1, CompradorID: "u1"})

	*reloj = reloj.Add(9 * time.Minute)
	if n, _ := svc.ExpirarReservas(ctx, 10); n != 0 {
		t.Fatal("a los 9 min no debe expirar")
	}
	*reloj = reloj.Add(1 * time.Minute)
	n, err := svc.ExpirarReservas(ctx, 10)
	if err != nil || n != 1 {
		t.Fatalf("n=%d err=%v", n, err)
	}
	if m.asientos[as1].Estado != domain.AsientoLibre || m.reservas[r.ID].Estado != domain.ReservaExpirada {
		t.Error("asiento LIBRE y reserva EXPIRADA esperados")
	}
	if last := m.eventos[len(m.eventos)-1]; last.Topic() != "ReservaExpirada" {
		t.Errorf("último evento = %s", last.Topic())
	}
	if n, _ := svc.ExpirarReservas(ctx, 10); n != 0 {
		t.Error("expirar es idempotente")
	}
	// el asiento puede volver a reservarse
	if _, err := svc.ReservarAsiento(ctx, ReservarCmd{EventoID: ev, AsientoID: as1, CompradorID: "u2"}); err != nil {
		t.Fatalf("debería poder reservarse otra vez: %v", err)
	}
}

func TestConfirmarYLiberar(t *testing.T) {
	svc, m, _ := nuevoServicio(t)
	ctx := context.Background()
	r, _ := svc.ReservarAsiento(ctx, ReservarCmd{EventoID: ev, AsientoID: as1, CompradorID: "u1"})

	if err := svc.ConfirmarReserva(ctx, r.ID); err != nil {
		t.Fatal(err)
	}
	if err := svc.ConfirmarReserva(ctx, r.ID); err != nil {
		t.Fatal("confirmar es idempotente:", err)
	}
	if m.asientos[as1].Estado != domain.AsientoVendido {
		t.Error("asiento VENDIDO esperado")
	}
	if err := svc.LiberarReserva(ctx, r.ID); !errors.Is(err, domain.ErrReservaNoActiva) {
		t.Errorf("una reserva confirmada no se libera: %v", err)
	}
}

func TestLiberarCompensa(t *testing.T) {
	svc, m, _ := nuevoServicio(t)
	ctx := context.Background()
	r, _ := svc.ReservarAsiento(ctx, ReservarCmd{EventoID: ev, AsientoID: as1, CompradorID: "u1"})
	if err := svc.LiberarReserva(ctx, r.ID); err != nil {
		t.Fatal(err)
	}
	if err := svc.LiberarReserva(ctx, r.ID); err != nil {
		t.Fatal("liberar es idempotente:", err)
	}
	if m.asientos[as1].Estado != domain.AsientoLibre {
		t.Error("asiento LIBRE esperado")
	}
}
