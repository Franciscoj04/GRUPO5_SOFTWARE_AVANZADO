package domain

import "ticketera/internal/shared/kernel"

// OrdenCreada: Pagos debe cobrar la orden.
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

func (OrdenCreada) Topic() string           { return "OrdenCreada" }
func (e OrdenCreada) Key() string           { return e.OrdenID }
func (e OrdenCreada) Meta() kernel.Metadata { return e.Metadata }
