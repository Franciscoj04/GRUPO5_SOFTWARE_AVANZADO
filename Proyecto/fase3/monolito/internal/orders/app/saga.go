package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"ticketera/internal/orders/domain"
)

// Eventos que Órdenes consume. Son SU modelo de los eventos de otros módulos (anti-corrupción):
// solo declara los campos que necesita. Los nombres JSON coinciden con los esquemas .avsc.

type PagoAprobado struct {
	EventID string `json:"event_id"`
	OrdenID string `json:"orden_id"`
}

type PagoRechazado struct {
	EventID string `json:"event_id"`
	OrdenID string `json:"orden_id"`
	Motivo  string `json:"motivo"`
}

type BoletoEmitido struct {
	EventID  string `json:"event_id"`
	OrdenID  string `json:"orden_id"`
	CodigoQR string `json:"codigo_qr"`
}

type ReservaExpirada struct {
	EventID   string `json:"event_id"`
	ReservaID string `json:"reserva_id"`
}

// ---------------------------------------------------------------------------------------------
// Saga de compra (ORQUESTADA por Órdenes):
//
//   CrearOrden ──▶ PENDIENTE_PAGO ──PagoAprobado──▶ PAGADA ──BoletoEmitido──▶ COMPLETADA
//                        │
//                        ├─PagoRechazado──▶ (compensa: liberar reserva) ──▶ CANCELADA
//                        └─ReservaExpirada─▶ CANCELADA
//
// Todos los manejadores son IDEMPOTENTES por estado: reentregar el mismo evento (Kafka es "al
// menos una vez") o perder Redis no cambia el resultado. Los comandos a Inventario van ANTES de
// la transacción local y también son idempotentes, así un fallo a medias se reintenta sin riesgo.
// ---------------------------------------------------------------------------------------------

// OnPagoAprobado: confirma la reserva (asiento VENDIDO) y marca la orden PAGADA.
func (s *Service) OnPagoAprobado(ctx context.Context, e PagoAprobado) error {
	o, err := s.lectura.ObtenerOrden(ctx, e.OrdenID)
	if err != nil {
		return err
	}
	switch o.Estado {
	case domain.OrdenPagada, domain.OrdenCompletada:
		return nil // duplicado
	case domain.OrdenCancelada:
		slog.Error("pago aprobado para una orden ya cancelada: REQUIERE REEMBOLSO",
			"orden_id", o.ID, "motivo_cancelacion", o.MotivoCancelacion)
		return nil
	}
	if err := s.reservas.ConfirmarReserva(ctx, o.ReservaID); err != nil {
		if errors.Is(err, domain.ErrReservaNoVigente) {
			// El asiento se perdió (expiró) antes de confirmarse: no se puede entregar el boleto.
			slog.Error("pago aprobado pero la reserva ya no existe: REQUIERE REEMBOLSO", "orden_id", o.ID)
			return s.cancelar(ctx, o.ID, "RESERVA_PERDIDA_TRAS_PAGO")
		}
		return err
	}
	return s.transicionar(ctx, o.ID, func(o *domain.Orden) error { return o.MarcarPagada() })
}

// OnPagoRechazado: COMPENSACIÓN. Libera el asiento y cancela la orden.
func (s *Service) OnPagoRechazado(ctx context.Context, e PagoRechazado) error {
	o, err := s.lectura.ObtenerOrden(ctx, e.OrdenID)
	if err != nil {
		return err
	}
	if o.Estado != domain.OrdenPendientePago {
		return nil // duplicado o ya resuelta
	}
	if err := s.reservas.LiberarReserva(ctx, o.ReservaID); err != nil {
		return err
	}
	return s.cancelar(ctx, o.ID, fmt.Sprintf("PAGO_RECHAZADO:%s", e.Motivo))
}

// OnBoletoEmitido: cierra la Saga. Si llega antes que PagoAprobado (son tópicos distintos y no hay
// orden garantizado entre ellos) devuelve un error reintentable.
func (s *Service) OnBoletoEmitido(ctx context.Context, e BoletoEmitido) error {
	o, err := s.lectura.ObtenerOrden(ctx, e.OrdenID)
	if err != nil {
		return err
	}
	switch o.Estado {
	case domain.OrdenCompletada:
		return nil
	case domain.OrdenPendientePago:
		return domain.ErrOrdenNoPagadaAun
	case domain.OrdenCancelada:
		slog.Error("boleto emitido para una orden cancelada", "orden_id", o.ID)
		return nil
	}
	return s.transicionar(ctx, o.ID, func(o *domain.Orden) error { return o.Completar(e.CodigoQR) })
}

// OnReservaExpirada: si la orden seguía esperando pago, se cancela (Inventario ya liberó el asiento).
func (s *Service) OnReservaExpirada(ctx context.Context, e ReservaExpirada) error {
	o, err := s.lectura.OrdenPorReserva(ctx, e.ReservaID)
	if errors.Is(err, domain.ErrOrdenNoEncontrada) {
		return nil // reserva sin orden: nada que compensar
	}
	if err != nil {
		return err
	}
	if o.Estado != domain.OrdenPendientePago {
		return nil
	}
	return s.cancelar(ctx, o.ID, "RESERVA_EXPIRADA")
}

func (s *Service) cancelar(ctx context.Context, ordenID, motivo string) error {
	return s.transicionar(ctx, ordenID, func(o *domain.Orden) error { return o.Cancelar(motivo) })
}

// transicionar aplica un cambio de estado bajo bloqueo de fila. Si otro proceso ya movió la orden
// (carrera entre eventos), la transición inválida se interpreta como "ya resuelto" y no es error.
func (s *Service) transicionar(ctx context.Context, ordenID string, cambio func(*domain.Orden) error) error {
	return s.uow.Ejecutar(ctx, func(tx Tx) error {
		o, err := tx.OrdenParaActualizar(ctx, ordenID)
		if err != nil {
			return err
		}
		if err := cambio(&o); err != nil {
			if errors.Is(err, domain.ErrTransicionInvalida) {
				slog.Info("transición ignorada: la orden ya cambió de estado", "orden_id", o.ID, "estado", o.Estado)
				return nil
			}
			return err
		}
		return tx.ActualizarOrden(ctx, o)
	})
}
