package app

import (
	"context"
	"errors"
	"time"

	"ticketera/internal/orders/domain"
	"ticketera/internal/shared/kernel"
)

// ReservaInfo es lo único que Órdenes sabe de una reserva (modelo propio, anti-corrupción).
type ReservaInfo struct {
	ReservaID, EventoID, AsientoID, ZonaID, CompradorID string
	Activa                                              bool // estado ACTIVA en Inventario
	ExpiraEn                                            time.Time
}

// Puertos de salida hacia otros módulos. Los implementan adaptadores (internal/orders/adapters/gateways).
type Reservas interface {
	// ObtenerReserva devuelve domain.ErrReservaNoEncontrada si no existe.
	ObtenerReserva(ctx context.Context, id string) (ReservaInfo, error)
	// Comandos de la Saga sobre Inventario. Ambos son idempotentes.
	// Devuelven domain.ErrReservaNoVigente si la reserva ya no admite el cambio.
	ConfirmarReserva(ctx context.Context, id string) error
	LiberarReserva(ctx context.Context, id string) error
}

type Precios interface {
	PrecioZona(ctx context.Context, eventoID, zonaID string) (centavos int64, moneda string, err error)
}

type Lectura interface {
	ObtenerOrden(ctx context.Context, id string) (domain.Orden, error)
	OrdenPorClave(ctx context.Context, compradorID, clave string) (domain.Orden, error)
	OrdenPorReserva(ctx context.Context, reservaID string) (domain.Orden, error)
}

type Tx interface {
	// GuardarOrden devuelve domain.ErrReservaYaTieneOrden si la reserva ya tiene orden.
	GuardarOrden(ctx context.Context, o domain.Orden) error
	OrdenParaActualizar(ctx context.Context, id string) (domain.Orden, error)
	ActualizarOrden(ctx context.Context, o domain.Orden) error
	Publicar(ctx context.Context, e kernel.Event) error
}

type UnitOfWork interface {
	Ejecutar(ctx context.Context, fn func(Tx) error) error
}

type Service struct {
	lectura  Lectura
	uow      UnitOfWork
	reservas Reservas
	precios  Precios
	ahora    func() time.Time
}

func NewService(l Lectura, u UnitOfWork, r Reservas, p Precios) *Service {
	return &Service{lectura: l, uow: u, reservas: r, precios: p, ahora: time.Now}
}

func (s *Service) ConReloj(f func() time.Time) *Service { s.ahora = f; return s }

type CrearOrdenCmd struct {
	ReservaID, CompradorID, MetodoPago, IdempotencyKey string
}

// CrearOrden valida la reserva, calcula el monto con el precio de la zona, guarda la orden en estado
// PENDIENTE_PAGO y publica OrdenCreada (Outbox) en la misma transacción. Con eso arranca la Saga.
func (s *Service) CrearOrden(ctx context.Context, cmd CrearOrdenCmd) (domain.Orden, error) {
	if !kernel.EsUUID(cmd.ReservaID) || cmd.CompradorID == "" {
		return domain.Orden{}, domain.ErrDatosInvalidos
	}
	if cmd.MetodoPago == "" {
		cmd.MetodoPago = domain.PagoTarjetaOK
	}
	if !domain.MetodoPagoValido(cmd.MetodoPago) {
		return domain.Orden{}, domain.ErrMetodoPagoInvalido
	}

	// Lecturas y llamadas a otros módulos ANTES de abrir la transacción: así no se retiene una
	// conexión del pool mientras se espera otra (evita bloqueos bajo ráfagas).
	if cmd.IdempotencyKey != "" {
		o, err := s.lectura.OrdenPorClave(ctx, cmd.CompradorID, cmd.IdempotencyKey)
		if err == nil {
			return o, nil // reintento del mismo cliente: devuelve la misma orden
		}
		if !errors.Is(err, domain.ErrOrdenNoEncontrada) {
			return domain.Orden{}, err
		}
	}
	info, err := s.reservas.ObtenerReserva(ctx, cmd.ReservaID)
	if err != nil {
		return domain.Orden{}, err
	}
	ahora := s.ahora()
	if info.CompradorID != cmd.CompradorID {
		return domain.Orden{}, domain.ErrReservaAjena
	}
	if !info.Activa || !ahora.Before(info.ExpiraEn) {
		return domain.Orden{}, domain.ErrReservaNoVigente
	}
	monto, moneda, err := s.precios.PrecioZona(ctx, info.EventoID, info.ZonaID)
	if err != nil {
		return domain.Orden{}, err
	}
	o, err := domain.NuevaOrden(kernel.NuevoID(), info.ReservaID, info.EventoID, info.AsientoID,
		cmd.CompradorID, monto, moneda, cmd.MetodoPago, cmd.IdempotencyKey, ahora)
	if err != nil {
		return domain.Orden{}, err
	}
	// Orden + evento OrdenCreada en la MISMA transacción (Outbox). Aquí empieza la Saga.
	err = s.uow.Ejecutar(ctx, func(tx Tx) error {
		if err := tx.GuardarOrden(ctx, o); err != nil {
			return err
		}
		return tx.Publicar(ctx, domain.OrdenCreada{
			Metadata: kernel.NuevaMetadata(ctx, ahora),
			OrdenID:  o.ID, ReservaID: o.ReservaID, EventoID: o.EventoID, AsientoID: o.AsientoID,
			CompradorID: o.CompradorID, MontoCentavos: o.MontoCentavos, Moneda: o.Moneda, MetodoPago: o.MetodoPago,
		})
	})
	if err != nil {
		return domain.Orden{}, err
	}
	return o, nil
}

// ConsultarOrden: el comprador solo ve sus órdenes; organizador-staff y administrador ven cualquiera.
// Una orden ajena se reporta como inexistente para no filtrar su existencia.
func (s *Service) ConsultarOrden(ctx context.Context, ordenID, solicitanteID string) (domain.Orden, error) {
	if !kernel.EsUUID(ordenID) {
		return domain.Orden{}, domain.ErrDatosInvalidos
	}
	o, err := s.lectura.ObtenerOrden(ctx, ordenID)
	if err != nil {
		return domain.Orden{}, err
	}
	if o.CompradorID != solicitanteID && !kernel.TieneRol(ctx, kernel.RolOrganizador, kernel.RolAdministrador) {
		return domain.Orden{}, domain.ErrOrdenNoEncontrada
	}
	return o, nil
}
