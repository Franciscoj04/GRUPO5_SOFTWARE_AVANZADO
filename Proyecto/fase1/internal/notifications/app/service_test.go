package app

import (
	"context"
	"errors"
	"testing"
	"time"

	"ticketera/internal/notifications/domain"
	"ticketera/internal/shared/kernel"
)

type memoria struct {
	ordenes map[string]domain.OrdenContexto
	boletos map[string]domain.Boleto
	eventos []kernel.Event
}

func nuevaMemoria() *memoria {
	return &memoria{ordenes: map[string]domain.OrdenContexto{}, boletos: map[string]domain.Boleto{}}
}

func (m *memoria) Ejecutar(_ context.Context, fn func(Tx) error) error { return fn(m) }

func (m *memoria) GuardarOrdenContexto(_ context.Context, o domain.OrdenContexto) error {
	m.ordenes[o.OrdenID] = o
	return nil
}

func (m *memoria) OrdenContexto(_ context.Context, id string) (domain.OrdenContexto, error) {
	o, ok := m.ordenes[id]
	if !ok {
		return domain.OrdenContexto{}, domain.ErrOrdenContextoNoEncontrado
	}
	return o, nil
}

func (m *memoria) MarcarOrdenPorID(_ context.Context, id string, estado domain.EstadoContexto) error {
	o, ok := m.ordenes[id]
	if !ok {
		return domain.ErrOrdenContextoNoEncontrado
	}
	if o.Estado == domain.ContextoPendientePago {
		o.Estado = estado
		m.ordenes[id] = o
	}
	return nil
}

func (m *memoria) MarcarOrdenPorReserva(_ context.Context, reservaID string, estado domain.EstadoContexto) error {
	for id, o := range m.ordenes {
		if o.ReservaID == reservaID {
			return m.MarcarOrdenPorID(context.Background(), id, estado)
		}
	}
	return domain.ErrOrdenContextoNoEncontrado
}

func (m *memoria) BoletoPorOrden(_ context.Context, id string) (domain.Boleto, error) {
	b, ok := m.boletos[id]
	if !ok {
		return domain.Boleto{}, domain.ErrBoletoNoEncontrado
	}
	return b, nil
}

func (m *memoria) GuardarBoleto(_ context.Context, b domain.Boleto) (bool, error) {
	if _, ok := m.boletos[b.OrdenID]; ok {
		return false, nil
	}
	m.boletos[b.OrdenID] = b
	return true, nil
}

func (m *memoria) Publicar(_ context.Context, e kernel.Event) error {
	m.eventos = append(m.eventos, e)
	return nil
}

func orden() domain.OrdenCreada {
	return domain.OrdenCreada{
		Metadata: kernel.Metadata{EventID: "orden-evento-1", CorrelationID: "corr-1", OccurredAt: time.Now().UTC()},
		OrdenID:  "orden-1", ReservaID: "reserva-1", EventoID: "evento-1", AsientoID: "asiento-1",
		CompradorID: "comprador-1", MontoCentavos: 12000, Moneda: "GTQ",
	}
}

func TestEmiteBoletoConQRYEsIdempotente(t *testing.T) {
	m := nuevaMemoria()
	svc := NewService(m, "secreto-fijo").ConReloj(func() time.Time { return time.Unix(100, 0).UTC() })
	if err := svc.OnOrdenCreada(context.Background(), orden()); err != nil {
		t.Fatal(err)
	}
	pago := domain.PagoAprobado{Metadata: kernel.Metadata{EventID: "pago-1", CorrelationID: "corr-1"}, OrdenID: "orden-1"}
	if err := svc.OnPagoAprobado(context.Background(), pago); err != nil {
		t.Fatal(err)
	}
	if err := svc.OnPagoAprobado(context.Background(), pago); err != nil {
		t.Fatal(err)
	}
	if len(m.boletos) != 1 || len(m.eventos) != 1 || m.eventos[0].Topic() != "BoletoEmitido" {
		t.Fatalf("boletos=%d eventos=%d", len(m.boletos), len(m.eventos))
	}
	if m.boletos["orden-1"].CodigoQR == "" {
		t.Fatal("el código QR no debe estar vacío")
	}
}

func TestPagoAntesDeOrdenSePuedeReintentar(t *testing.T) {
	m := nuevaMemoria()
	err := NewService(m, "secreto").OnPagoAprobado(context.Background(), domain.PagoAprobado{OrdenID: "orden-1"})
	if !errors.Is(err, domain.ErrOrdenContextoNoEncontrado) {
		t.Fatalf("error = %v", err)
	}
}

func TestPagoAprobadoTardioNoEmiteBoletoTrasRechazo(t *testing.T) {
	m := nuevaMemoria()
	svc := NewService(m, "secreto")
	if err := svc.OnOrdenCreada(context.Background(), orden()); err != nil {
		t.Fatal(err)
	}
	if err := svc.OnPagoRechazado(context.Background(), domain.PagoRechazado{OrdenID: "orden-1"}); err != nil {
		t.Fatal(err)
	}
	if err := svc.OnPagoAprobado(context.Background(), domain.PagoAprobado{OrdenID: "orden-1"}); err != nil {
		t.Fatal(err)
	}
	if len(m.boletos) != 0 || len(m.eventos) != 0 {
		t.Fatalf("un pago tardío no debe emitir boleto: boletos=%d eventos=%d", len(m.boletos), len(m.eventos))
	}
}

func TestReservaExpiradaSinOrdenNoBloqueaConsumidor(t *testing.T) {
	m := nuevaMemoria()
	err := NewService(m, "secreto").OnReservaExpirada(context.Background(), domain.ReservaExpirada{ReservaID: "sin-orden"})
	if err != nil {
		t.Fatalf("una reserva sin orden no debe reintentarse indefinidamente: %v", err)
	}
}
