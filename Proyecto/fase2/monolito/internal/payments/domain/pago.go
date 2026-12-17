package domain

import (
	"errors"
	"time"

	"ticketera/internal/shared/kernel"
)

type EstadoPago string

const (
	PagoAprobado  EstadoPago = "APROBADO"
	PagoRechazado EstadoPago = "RECHAZADO"
)

const (
	MetodoTarjetaOK           = "TARJETA_OK"
	MetodoTarjetaRechazada    = "TARJETA_RECHAZADA"
	MetodoFondosInsuficientes = "FONDOS_INSUFICIENTES"
)

const (
	MotivoTarjetaRechazada    = "TARJETA_RECHAZADA"
	MotivoFondosInsuficientes = "FONDOS_INSUFICIENTES"
	MotivoErrorTecnico        = "ERROR_TECNICO"
)

var (
	ErrDatosInvalidos   = errors.New("orden creada con datos inválidos para pagos")
	ErrPagoNoEncontrado = errors.New("pago no encontrado")
)

type Pago struct {
	ID            string
	EventID       string
	OrdenID       string
	MontoCentavos int64
	Moneda        string
	Estado        EstadoPago
	Motivo        string
	Detalle       string
	CorrelationID string
	CreadoEn      time.Time
}

// OrdenCreada es el modelo anti-corrupción que Pagos recibe de Órdenes.
type OrdenCreada struct {
	kernel.Metadata
	OrdenID       string `json:"orden_id"`
	ReservaID     string `json:"reserva_id"`
	EventoID      string `json:"evento_id"`
	AsientoID     string `json:"asiento_id"`
	CompradorID   string `json:"comprador_id"`
	MontoCentavos int64  `json:"monto_centavos"`
	Moneda        string `json:"moneda"`
	MetodoPago    string `json:"metodo_pago"`
}

// PagoAprobado es publicado por Pagos y consumido por Órdenes y Notificaciones.
type PagoAprobadoEvento struct {
	kernel.Metadata
	PagoID        string `json:"pago_id"`
	OrdenID       string `json:"orden_id"`
	MontoCentavos int64  `json:"monto_centavos"`
	Moneda        string `json:"moneda"`
}

func (PagoAprobadoEvento) Topic() string           { return "PagoAprobado" }
func (e PagoAprobadoEvento) Key() string           { return e.OrdenID }
func (e PagoAprobadoEvento) Meta() kernel.Metadata { return e.Metadata }

// PagoRechazadoEvento dispara la compensación de la Saga.
type PagoRechazadoEvento struct {
	kernel.Metadata
	PagoID  string  `json:"pago_id"`
	OrdenID string  `json:"orden_id"`
	Motivo  string  `json:"motivo"`
	Detalle *string `json:"detalle"`
}

func (PagoRechazadoEvento) Topic() string           { return "PagoRechazado" }
func (e PagoRechazadoEvento) Key() string           { return e.OrdenID }
func (e PagoRechazadoEvento) Meta() kernel.Metadata { return e.Metadata }
