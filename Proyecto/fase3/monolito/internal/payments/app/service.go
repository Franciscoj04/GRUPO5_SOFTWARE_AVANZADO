package app

import (
	"context"
	"errors"
	"time"

	"ticketera/internal/payments/domain"
	"ticketera/internal/shared/kernel"
)

type Lectura interface {
	PagoPorOrden(ctx context.Context, ordenID string) (domain.Pago, error)
}

type Tx interface {
	PagoPorOrden(ctx context.Context, ordenID string) (domain.Pago, error)
	// GuardarPago devuelve false cuando la orden o el evento ya fueron procesados.
	GuardarPago(ctx context.Context, pago domain.Pago) (bool, error)
	Publicar(ctx context.Context, e kernel.Event) error
}

type UnitOfWork interface {
	Ejecutar(ctx context.Context, fn func(Tx) error) error
}

type Service struct {
	lectura Lectura
	uow     UnitOfWork
	ahora   func() time.Time
}

func NewService(l Lectura, u UnitOfWork) *Service {
	return &Service{lectura: l, uow: u, ahora: time.Now}
}

func (s *Service) ConReloj(f func() time.Time) *Service { s.ahora = f; return s }

// ProcesarOrdenCreada simula el cobro y guarda el resultado junto con PagoAprobado o
// PagoRechazado en el Outbox dentro de la misma transacción.
func (s *Service) ProcesarOrdenCreada(ctx context.Context, e domain.OrdenCreada) error {
	if e.OrdenID == "" || e.MontoCentavos <= 0 || e.Moneda == "" {
		return domain.ErrDatosInvalidos
	}

	return s.uow.Ejecutar(ctx, func(tx Tx) error {
		if _, err := tx.PagoPorOrden(ctx, e.OrdenID); err == nil {
			return nil // Redis vacío o reentrega: la clave única de la orden mantiene idempotencia.
		} else if !errors.Is(err, domain.ErrPagoNoEncontrado) {
			return err
		}

		pago := domain.Pago{
			ID:            kernel.NuevoID(),
			EventID:       e.EventID,
			OrdenID:       e.OrdenID,
			MontoCentavos: e.MontoCentavos,
			Moneda:        e.Moneda,
			CorrelationID: e.CorrelationID,
			CreadoEn:      s.ahora().UTC(),
		}
		if pago.CorrelationID == "" {
			pago.CorrelationID = kernel.CorrelationID(ctx)
		}

		var evento kernel.Event
		switch e.MetodoPago {
		case "", domain.MetodoTarjetaOK:
			pago.Estado = domain.PagoAprobado
			evento = domain.PagoAprobadoEvento{
				Metadata:      metadata(ctx, e.CorrelationID, pago.CreadoEn),
				PagoID:        pago.ID,
				OrdenID:       e.OrdenID,
				MontoCentavos: e.MontoCentavos,
				Moneda:        e.Moneda,
			}
		case domain.MetodoTarjetaRechazada, domain.MetodoFondosInsuficientes:
			pago.Estado = domain.PagoRechazado
			pago.Motivo = e.MetodoPago
			detalle := detalleRechazo(e.MetodoPago)
			pago.Detalle = detalle
			evento = domain.PagoRechazadoEvento{
				Metadata: metadata(ctx, e.CorrelationID, pago.CreadoEn),
				PagoID:   pago.ID,
				OrdenID:  e.OrdenID,
				Motivo:   e.MetodoPago,
				Detalle:  &detalle,
			}
		default:
			pago.Estado = domain.PagoRechazado
			pago.Motivo = domain.MotivoErrorTecnico
			pago.Detalle = "método de pago no soportado"
			detalle := pago.Detalle
			evento = domain.PagoRechazadoEvento{
				Metadata: metadata(ctx, e.CorrelationID, pago.CreadoEn),
				PagoID:   pago.ID,
				OrdenID:  e.OrdenID,
				Motivo:   domain.MotivoErrorTecnico,
				Detalle:  &detalle,
			}
		}

		insertado, err := tx.GuardarPago(ctx, pago)
		if err != nil || !insertado {
			return err
		}
		return tx.Publicar(ctx, evento)
	})
}

func metadata(ctx context.Context, correlationID string, ahora time.Time) kernel.Metadata {
	m := kernel.NuevaMetadata(ctx, ahora)
	if correlationID != "" {
		m.CorrelationID = correlationID
	}
	return m
}

func detalleRechazo(metodo string) string {
	if metodo == domain.MetodoFondosInsuficientes {
		return "fondos insuficientes para completar el cobro"
	}
	return "la tarjeta fue rechazada por el emisor"
}
