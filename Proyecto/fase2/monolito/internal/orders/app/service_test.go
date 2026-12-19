package app

import (
	"context"
	"errors"
	"testing"
	"time"

	"ticketera/internal/orders/domain"
	"ticketera/internal/shared/kernel"
)

type fake struct {
	ordenes map[string]*domain.Orden
	eventos []kernel.Event
	reserva ReservaInfo
	errRes  error
	// comandos de la Saga sobre Inventario
	confirmadas, liberadas []string
	errConfirmar           error
}

func (f *fake) ObtenerOrden(_ context.Context, id string) (domain.Orden, error) {
	if o, ok := f.ordenes[id]; ok {
		return *o, nil
	}
	return domain.Orden{}, domain.ErrOrdenNoEncontrada
}
func (f *fake) Ejecutar(_ context.Context, fn func(Tx) error) error { return fn(f) }
func (f *fake) OrdenPorClave(_ context.Context, c, k string) (domain.Orden, error) {
	for _, o := range f.ordenes {
		if o.CompradorID == c && o.IdempotencyKey == k {
			return *o, nil
		}
	}
	return domain.Orden{}, domain.ErrOrdenNoEncontrada
}
func (f *fake) GuardarOrden(_ context.Context, o domain.Orden) error {
	for _, x := range f.ordenes {
		if x.ReservaID == o.ReservaID {
			return domain.ErrReservaYaTieneOrden
		}
	}
	f.ordenes[o.ID] = &o
	return nil
}
func (f *fake) OrdenParaActualizar(ctx context.Context, id string) (domain.Orden, error) {
	return f.ObtenerOrden(ctx, id)
}
func (f *fake) ActualizarOrden(_ context.Context, o domain.Orden) error {
	f.ordenes[o.ID] = &o
	return nil
}
func (f *fake) Publicar(_ context.Context, e kernel.Event) error {
	f.eventos = append(f.eventos, e)
	return nil
}
func (f *fake) OrdenPorReserva(_ context.Context, rid string) (domain.Orden, error) {
	for _, o := range f.ordenes {
		if o.ReservaID == rid {
			return *o, nil
		}
	}
	return domain.Orden{}, domain.ErrOrdenNoEncontrada
}
func (f *fake) ConfirmarReserva(_ context.Context, id string) error {
	if f.errConfirmar != nil {
		return f.errConfirmar
	}
	f.confirmadas = append(f.confirmadas, id)
	return nil
}
func (f *fake) LiberarReserva(_ context.Context, id string) error {
	f.liberadas = append(f.liberadas, id)
	return nil
}
func (f *fake) ObtenerReserva(context.Context, string) (ReservaInfo, error) {
	return f.reserva, f.errRes
}
func (f *fake) PrecioZona(context.Context, string, string) (int64, string, error) {
	return 12000, "GTQ", nil
}

const rid = "33333333-3333-4333-8333-333333333333"

func montar(t *testing.T) (*Service, *fake) {
	t.Helper()
	ahora := time.Date(2027, 1, 1, 10, 0, 0, 0, time.UTC)
	f := &fake{ordenes: map[string]*domain.Orden{}, reserva: ReservaInfo{
		ReservaID: rid, EventoID: "e", AsientoID: "a", ZonaID: "PLATEA", CompradorID: "u1",
		Activa: true, ExpiraEn: ahora.Add(5 * time.Minute),
	}}
	return NewService(f, f, f, f).ConReloj(func() time.Time { return ahora }), f
}

func TestCrearOrdenPublicaOrdenCreada(t *testing.T) {
	svc, f := montar(t)
	o, err := svc.CrearOrden(context.Background(), CrearOrdenCmd{ReservaID: rid, CompradorID: "u1"})
	if err != nil {
		t.Fatal(err)
	}
	if o.Estado != domain.OrdenPendientePago || o.MontoCentavos != 12000 || o.MetodoPago != domain.PagoTarjetaOK {
		t.Fatalf("orden inesperada: %+v", o)
	}
	if len(f.eventos) != 1 || f.eventos[0].Topic() != "OrdenCreada" || f.eventos[0].Key() != o.ID {
		t.Fatalf("eventos: %+v", f.eventos)
	}
}

func TestCrearOrdenRechazos(t *testing.T) {
	casos := []struct {
		nombre string
		prep   func(*fake)
		cmd    CrearOrdenCmd
		quiere error
	}{
		{"reserva ajena", func(f *fake) {}, CrearOrdenCmd{ReservaID: rid, CompradorID: "u2"}, domain.ErrReservaAjena},
		{"reserva inexistente", func(f *fake) { f.errRes = domain.ErrReservaNoEncontrada }, CrearOrdenCmd{ReservaID: rid, CompradorID: "u1"}, domain.ErrReservaNoEncontrada},
		{"reserva no activa", func(f *fake) { f.reserva.Activa = false }, CrearOrdenCmd{ReservaID: rid, CompradorID: "u1"}, domain.ErrReservaNoVigente},
		{"reserva vencida", func(f *fake) { f.reserva.ExpiraEn = time.Date(2027, 1, 1, 10, 0, 0, 0, time.UTC) }, CrearOrdenCmd{ReservaID: rid, CompradorID: "u1"}, domain.ErrReservaNoVigente},
		{"método inválido", func(f *fake) {}, CrearOrdenCmd{ReservaID: rid, CompradorID: "u1", MetodoPago: "BITCOIN"}, domain.ErrMetodoPagoInvalido},
		{"uuid inválido", func(f *fake) {}, CrearOrdenCmd{ReservaID: "x", CompradorID: "u1"}, domain.ErrDatosInvalidos},
	}
	for _, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			svc, f := montar(t)
			c.prep(f)
			if _, err := svc.CrearOrden(context.Background(), c.cmd); !errors.Is(err, c.quiere) {
				t.Fatalf("esperaba %v, got %v", c.quiere, err)
			}
			if len(f.eventos) != 0 || len(f.ordenes) != 0 {
				t.Error("un rechazo no debe dejar orden ni evento")
			}
		})
	}
}

func TestCrearOrdenDuplicadaYIdempotente(t *testing.T) {
	svc, _ := montar(t)
	ctx := context.Background()
	o1, _ := svc.CrearOrden(ctx, CrearOrdenCmd{ReservaID: rid, CompradorID: "u1", IdempotencyKey: "k"})
	o2, err := svc.CrearOrden(ctx, CrearOrdenCmd{ReservaID: rid, CompradorID: "u1", IdempotencyKey: "k"})
	if err != nil || o1.ID != o2.ID {
		t.Fatalf("mismo idempotency_key => misma orden: %v", err)
	}
	if _, err := svc.CrearOrden(ctx, CrearOrdenCmd{ReservaID: rid, CompradorID: "u1"}); !errors.Is(err, domain.ErrReservaYaTieneOrden) {
		t.Fatalf("segunda orden sobre la misma reserva: %v", err)
	}
}

func TestConsultarOrdenAutorizacion(t *testing.T) {
	svc, _ := montar(t)
	o, _ := svc.CrearOrden(context.Background(), CrearOrdenCmd{ReservaID: rid, CompradorID: "u1"})

	if _, err := svc.ConsultarOrden(context.Background(), o.ID, "u1"); err != nil {
		t.Fatal("el dueño ve su orden:", err)
	}
	if _, err := svc.ConsultarOrden(context.Background(), o.ID, "u2"); !errors.Is(err, domain.ErrOrdenNoEncontrada) {
		t.Fatal("otro comprador no debe verla")
	}
	staff := kernel.ConIdentidad(context.Background(), "s1", []string{kernel.RolOrganizador})
	if _, err := svc.ConsultarOrden(staff, o.ID, "s1"); err != nil {
		t.Fatal("organizador-staff ve cualquiera:", err)
	}
}
