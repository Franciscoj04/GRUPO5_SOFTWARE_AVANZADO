package domain

import (
	"errors"
	"time"
)

type EstadoOrden string

const (
	OrdenPendientePago EstadoOrden = "PENDIENTE_PAGO"
	OrdenPagada        EstadoOrden = "PAGADA"
	OrdenCompletada    EstadoOrden = "COMPLETADA"
	OrdenCancelada     EstadoOrden = "CANCELADA"
)

// Métodos de pago simulados; los interpreta el módulo Pagos.
const (
	PagoTarjetaOK           = "TARJETA_OK"
	PagoTarjetaRechazada    = "TARJETA_RECHAZADA"
	PagoFondosInsuficientes = "FONDOS_INSUFICIENTES"
)

var (
	ErrDatosInvalidos      = errors.New("datos inválidos")
	ErrMetodoPagoInvalido  = errors.New("método de pago inválido")
	ErrReservaNoEncontrada = errors.New("reserva no encontrada")
	ErrReservaAjena        = errors.New("la reserva pertenece a otro comprador")
	ErrReservaNoVigente    = errors.New("la reserva ya no está vigente")
	ErrReservaYaTieneOrden = errors.New("la reserva ya tiene una orden")
	ErrOrdenNoEncontrada   = errors.New("orden no encontrada")
	ErrOrdenNoPagadaAun    = errors.New("la orden aún no figura como pagada (evento fuera de orden)")
	ErrTransicionInvalida  = errors.New("transición de estado inválida")
)

type Orden struct {
	ID                string
	ReservaID         string
	EventoID          string
	AsientoID         string
	CompradorID       string
	Estado            EstadoOrden
	MontoCentavos     int64
	Moneda            string
	MetodoPago        string
	MotivoCancelacion string
	CodigoQR          string
	IdempotencyKey    string
	CreadaEn          time.Time
}

func MetodoPagoValido(m string) bool {
	return m == PagoTarjetaOK || m == PagoTarjetaRechazada || m == PagoFondosInsuficientes
}

func NuevaOrden(id, reservaID, eventoID, asientoID, compradorID string, monto int64, moneda, metodoPago, clave string, ahora time.Time) (Orden, error) {
	if id == "" || reservaID == "" || eventoID == "" || asientoID == "" || compradorID == "" || monto <= 0 || moneda == "" {
		return Orden{}, ErrDatosInvalidos
	}
	if !MetodoPagoValido(metodoPago) {
		return Orden{}, ErrMetodoPagoInvalido
	}
	return Orden{
		ID: id, ReservaID: reservaID, EventoID: eventoID, AsientoID: asientoID, CompradorID: compradorID,
		Estado: OrdenPendientePago, MontoCentavos: monto, Moneda: moneda, MetodoPago: metodoPago,
		IdempotencyKey: clave, CreadaEn: ahora.UTC(),
	}, nil
}

// Transiciones de la Saga: PENDIENTE_PAGO → PAGADA → COMPLETADA, o PENDIENTE_PAGO → CANCELADA.

func (o *Orden) MarcarPagada() error {
	if o.Estado != OrdenPendientePago {
		return ErrTransicionInvalida
	}
	o.Estado = OrdenPagada
	return nil
}

func (o *Orden) Completar(codigoQR string) error {
	if o.Estado != OrdenPagada || codigoQR == "" {
		return ErrTransicionInvalida
	}
	o.Estado = OrdenCompletada
	o.CodigoQR = codigoQR
	return nil
}

func (o *Orden) Cancelar(motivo string) error {
	if o.Estado != OrdenPendientePago {
		return ErrTransicionInvalida
	}
	o.Estado = OrdenCancelada
	o.MotivoCancelacion = motivo
	return nil
}
