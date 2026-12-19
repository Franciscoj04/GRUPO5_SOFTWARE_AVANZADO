package app

import (
	"context"
	"errors"
	"time"

	"ticketera/internal/inventory/domain"
	"ticketera/internal/shared/kernel"
)

// Lectura es el puerto de consultas (sin transacción).
type Lectura interface {
	Disponibilidad(ctx context.Context, eventoID, zonaID string, soloLibres bool) ([]domain.ResumenZona, []domain.Asiento, error)
	ObtenerReserva(ctx context.Context, id string) (domain.Reserva, error)
}

// Tx agrupa las operaciones que se ejecutan en UNA transacción (incluido el Outbox).
type Tx interface {
	ReservaPorClave(ctx context.Context, compradorID, clave string) (domain.Reserva, error)
	// BloquearAsiento pasa LIBRE→RESERVADO de forma atómica y devuelve la zona.
	// Solo un llamador concurrente puede ganar; el resto recibe ErrAsientoNoDisponible.
	BloquearAsiento(ctx context.Context, eventoID, asientoID string) (zonaID string, err error)
	GuardarReserva(ctx context.Context, r domain.Reserva) error
	ReservaParaActualizar(ctx context.Context, id string) (domain.Reserva, error)
	ActualizarReserva(ctx context.Context, r domain.Reserva) error
	CambiarEstadoAsiento(ctx context.Context, asientoID string, estado domain.EstadoAsiento) error
	ReservasVencidas(ctx context.Context, ahora time.Time, limite int) ([]domain.Reserva, error)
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

// ConReloj permite fijar el reloj en pruebas.
func (s *Service) ConReloj(f func() time.Time) *Service { s.ahora = f; return s }

func (s *Service) ObtenerDisponibilidad(ctx context.Context, eventoID, zonaID string, soloLibres bool) ([]domain.ResumenZona, []domain.Asiento, error) {
	if !kernel.EsUUID(eventoID) {
		return nil, nil, domain.ErrDatosInvalidos
	}
	resumen, asientos, err := s.lectura.Disponibilidad(ctx, eventoID, zonaID, soloLibres)
	if err != nil {
		return nil, nil, err
	}
	if len(resumen) == 0 {
		return nil, nil, domain.ErrEventoNoEncontrado
	}
	return resumen, asientos, nil
}

type ReservarCmd struct {
	EventoID, AsientoID, CompradorID, IdempotencyKey string
}

func (s *Service) ReservarAsiento(ctx context.Context, cmd ReservarCmd) (domain.Reserva, error) {
	if !kernel.EsUUID(cmd.EventoID) || !kernel.EsUUID(cmd.AsientoID) || cmd.CompradorID == "" {
		return domain.Reserva{}, domain.ErrDatosInvalidos
	}
	var out domain.Reserva
	err := s.uow.Ejecutar(ctx, func(tx Tx) error {
		if cmd.IdempotencyKey != "" {
			r, err := tx.ReservaPorClave(ctx, cmd.CompradorID, cmd.IdempotencyKey)
			if err == nil {
				out = r // reintento del mismo cliente: devuelve la misma reserva
				return nil
			}
			if !errors.Is(err, domain.ErrReservaNoEncontrada) {
				return err
			}
		}
		zona, err := tx.BloquearAsiento(ctx, cmd.EventoID, cmd.AsientoID)
		if err != nil {
			if cmd.IdempotencyKey != "" && errors.Is(err, domain.ErrAsientoNoDisponible) {
				r, lookupErr := tx.ReservaPorClave(ctx, cmd.CompradorID, cmd.IdempotencyKey)
				if lookupErr == nil {
					out = r
					return nil
				}
				if !errors.Is(lookupErr, domain.ErrReservaNoEncontrada) {
					return lookupErr
				}
			}
			return err
		}
		ahora := s.ahora()
		r, err := domain.NuevaReserva(kernel.NuevoID(), cmd.EventoID, cmd.AsientoID, zona, cmd.CompradorID, cmd.IdempotencyKey, ahora)
		if err != nil {
			return err
		}
		if err := tx.GuardarReserva(ctx, r); err != nil {
			return err
		}
		if err := tx.Publicar(ctx, domain.ReservaCreada{
			Metadata:  kernel.NuevaMetadata(ctx, ahora),
			ReservaID: r.ID, EventoID: r.EventoID, AsientoID: r.AsientoID,
			CompradorID: r.CompradorID, ExpiraEn: r.ExpiraEn,
		}); err != nil {
			return err
		}
		out = r
		return nil
	})
	return out, err
}

func (s *Service) ObtenerReserva(ctx context.Context, id string) (domain.Reserva, error) {
	if !kernel.EsUUID(id) {
		return domain.Reserva{}, domain.ErrDatosInvalidos
	}
	return s.lectura.ObtenerReserva(ctx, id)
}

// ConfirmarReserva (la usa la Saga al aprobarse el pago): reserva→CONFIRMADA y asiento→VENDIDO. Idempotente.
func (s *Service) ConfirmarReserva(ctx context.Context, id string) error {
	return s.uow.Ejecutar(ctx, func(tx Tx) error {
		r, err := tx.ReservaParaActualizar(ctx, id)
		if err != nil {
			return err
		}
		if r.Estado == domain.ReservaConfirmada {
			return nil
		}
		if err := r.Confirmar(); err != nil {
			return err
		}
		if err := tx.ActualizarReserva(ctx, r); err != nil {
			return err
		}
		return tx.CambiarEstadoAsiento(ctx, r.AsientoID, domain.AsientoVendido)
	})
}

// LiberarReserva (compensación de la Saga): reserva→LIBERADA y asiento→LIBRE. Idempotente.
func (s *Service) LiberarReserva(ctx context.Context, id string) error {
	return s.uow.Ejecutar(ctx, func(tx Tx) error {
		r, err := tx.ReservaParaActualizar(ctx, id)
		if err != nil {
			return err
		}
		if r.Estado == domain.ReservaLiberada || r.Estado == domain.ReservaExpirada {
			return nil
		}
		if err := r.Liberar(); err != nil {
			return err // una reserva CONFIRMADA no se libera
		}
		if err := tx.ActualizarReserva(ctx, r); err != nil {
			return err
		}
		return tx.CambiarEstadoAsiento(ctx, r.AsientoID, domain.AsientoLibre)
	})
}

// ExpirarReservas libera las reservas ACTIVAS vencidas y emite ReservaExpirada. Devuelve cuántas expiró.
func (s *Service) ExpirarReservas(ctx context.Context, limite int) (int, error) {
	n := 0
	err := s.uow.Ejecutar(ctx, func(tx Tx) error {
		n = 0
		ahora := s.ahora()
		vencidas, err := tx.ReservasVencidas(ctx, ahora, limite)
		if err != nil {
			return err
		}
		for _, r := range vencidas {
			if err := r.Expirar(); err != nil {
				return err
			}
			if err := tx.ActualizarReserva(ctx, r); err != nil {
				return err
			}
			if err := tx.CambiarEstadoAsiento(ctx, r.AsientoID, domain.AsientoLibre); err != nil {
				return err
			}
			if err := tx.Publicar(ctx, domain.ReservaExpiradaEvento{
				Metadata:  kernel.NuevaMetadata(ctx, ahora),
				ReservaID: r.ID, EventoID: r.EventoID, AsientoID: r.AsientoID, CompradorID: r.CompradorID,
			}); err != nil {
				return err
			}
			n++
		}
		return nil
	})
	return n, err
}
