package domain

import (
	"errors"
	"time"

	"ticketera/internal/shared/kernel"
)

var (
	ErrDatosInvalidos            = errors.New("datos inválidos para notificaciones")
	ErrOrdenContextoNoEncontrado = errors.New("contexto de orden no encontrado")
	ErrBoletoNoEncontrado        = errors.New("boleto no encontrado")
	ErrBoletoYaUsado             = errors.New("boleto ya usado")
)

type EstadoContexto string

const (
	ContextoPendientePago   EstadoContexto = "PENDIENTE_PAGO"
	ContextoPagoAprobado    EstadoContexto = "PAGO_APROBADO"
	ContextoPagoRechazado   EstadoContexto = "PAGO_RECHAZADO"
	ContextoReservaExpirada EstadoContexto = "RESERVA_EXPIRADA"
)

type OrdenContexto struct {
	OrdenID       string
	EventID       string
	ReservaID     string
	EventoID      string
	AsientoID     string
	CompradorID   string
	MontoCentavos int64
	Moneda        string
	Estado        EstadoContexto
	CreadoEn      time.Time
}

type Boleto struct {
	ID            string
	EventID       string
	OrdenID       string
	EventoID      string
	AsientoID     string
	CompradorID   string
	CodigoQR      string
	CorrelationID string
	EmitidoEn     time.Time
}

// OrdenCreada es una copia local mínima que permite emitir el boleto sin leer orders.ordenes.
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

type PagoAprobado struct {
	kernel.Metadata
	PagoID        string `json:"pago_id"`
	OrdenID       string `json:"orden_id"`
	MontoCentavos int64  `json:"monto_centavos"`
	Moneda        string `json:"moneda"`
}

type PagoRechazado struct {
	kernel.Metadata
	PagoID  string `json:"pago_id"`
	OrdenID string `json:"orden_id"`
	Motivo  string `json:"motivo"`
	Detalle string `json:"detalle"`
}

type ReservaExpirada struct {
	kernel.Metadata
	ReservaID string `json:"reserva_id"`
}

type BoletoEmitido struct {
	kernel.Metadata
	BoletoID    string `json:"boleto_id"`
	OrdenID     string `json:"orden_id"`
	EventoID    string `json:"evento_id"`
	AsientoID   string `json:"asiento_id"`
	CompradorID string `json:"comprador_id"`
	CodigoQR    string `json:"codigo_qr"`
}

func (BoletoEmitido) Topic() string           { return "BoletoEmitido" }
func (e BoletoEmitido) Key() string           { return e.OrdenID }
func (e BoletoEmitido) Meta() kernel.Metadata { return e.Metadata }
