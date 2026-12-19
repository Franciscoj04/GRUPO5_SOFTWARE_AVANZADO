package app

import (
	"context"
	"errors"
	"testing"
	"time"

	"ticketera/internal/payments/domain"
	"ticketera/internal/shared/kernel"
)

type memoria struct {
	pagos   map[string]domain.Pago
	eventos []kernel.Event
}

func nuevaMemoria() *memoria { return &memoria{pagos: map[string]domain.Pago{}} }

func (m *memoria) Ejecutar(_ context.Context, fn func(Tx) error) error { return fn(m) }

func (m *memoria) PagoPorOrden(_ context.Context, ordenID string) (domain.Pago, error) {
	p, ok := m.pagos[ordenID]
	if !ok {
		return domain.Pago{}, domain.ErrPagoNoEncontrado
	}
	return p, nil
}

func (m *memoria) GuardarPago(_ context.Context, p domain.Pago) (bool, error) {
	if _, ok := m.pagos[p.OrdenID]; ok {
		return false, nil
	}
	m.pagos[p.OrdenID] = p
	return true, nil
}

func (m *memoria) Publicar(_ context.Context, e kernel.Event) error {
	m.eventos = append(m.eventos, e)
	return nil
}

func ordenCreada(metodo string) domain.OrdenCreada {
	return domain.OrdenCreada{
		Metadata: kernel.Metadata{EventID: "orden-evento-1", CorrelationID: "corr-1", OccurredAt: time.Now().UTC()},
		OrdenID:  "orden-1", MontoCentavos: 12000, Moneda: "GTQ", MetodoPago: metodo,
	}
}

func TestProcesarOrdenPublicaPagoAprobado(t *testing.T) {
	m := nuevaMemoria()
	svc := NewService(m, m).ConReloj(func() time.Time { return time.Unix(100, 0).UTC() })
	if err := svc.ProcesarOrdenCreada(context.Background(), ordenCreada(domain.MetodoTarjetaOK)); err != nil {
		t.Fatal(err)
	}
	if got := m.pagos["orden-1"].Estado; got != domain.PagoAprobado {
		t.Fatalf("estado = %s", got)
	}
	if len(m.eventos) != 1 || m.eventos[0].Topic() != "PagoAprobado" {
		t.Fatalf("eventos = %v", m.eventos)
	}
}

func TestPagoRechazadoCompensaConMotivo(t *testing.T) {
	m := nuevaMemoria()
	svc := NewService(m, m)
	if err := svc.ProcesarOrdenCreada(context.Background(), ordenCreada(domain.MetodoFondosInsuficientes)); err != nil {
		t.Fatal(err)
	}
	pago := m.pagos["orden-1"]
	if pago.Estado != domain.PagoRechazado || pago.Motivo != domain.MotivoFondosInsuficientes {
		t.Fatalf("pago = %+v", pago)
	}
	if len(m.eventos) != 1 || m.eventos[0].Topic() != "PagoRechazado" {
		t.Fatalf("eventos = %v", m.eventos)
	}
}

func TestOrdenCreadaDuplicadaNoDuplicaCobro(t *testing.T) {
	m := nuevaMemoria()
	svc := NewService(m, m)
	e := ordenCreada(domain.MetodoTarjetaOK)
	if err := svc.ProcesarOrdenCreada(context.Background(), e); err != nil {
		t.Fatal(err)
	}
	if err := svc.ProcesarOrdenCreada(context.Background(), e); err != nil {
		t.Fatal(err)
	}
	if len(m.pagos) != 1 || len(m.eventos) != 1 {
		t.Fatalf("pagos=%d eventos=%d", len(m.pagos), len(m.eventos))
	}
}

func TestRechazaOrdenSinMonto(t *testing.T) {
	m := nuevaMemoria()
	e := ordenCreada(domain.MetodoTarjetaOK)
	e.MontoCentavos = 0
	if err := NewService(m, m).ProcesarOrdenCreada(context.Background(), e); !errors.Is(err, domain.ErrDatosInvalidos) {
		t.Fatalf("error = %v", err)
	}
}
