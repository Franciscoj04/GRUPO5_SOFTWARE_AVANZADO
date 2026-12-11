package domain

import (
	"time"

	"ticketera/internal/shared/kernel"
)

// ReservaCreada: Inventario reservó un asiento por 10 minutos.
type ReservaCreada struct {
	kernel.Metadata
	ReservaID   string    `json:"reserva_id"`
	EventoID    string    `json:"evento_id"`
	AsientoID   string    `json:"asiento_id"`
	CompradorID string    `json:"comprador_id"`
	ExpiraEn    time.Time `json:"expira_en"`
}

func (ReservaCreada) Topic() string           { return "ReservaCreada" }
func (e ReservaCreada) Key() string           { return e.AsientoID }
func (e ReservaCreada) Meta() kernel.Metadata { return e.Metadata }

// ReservaExpirada: la reserva venció sin pago; el asiento volvió a LIBRE.
type ReservaExpiradaEvento struct {
	kernel.Metadata
	ReservaID   string `json:"reserva_id"`
	EventoID    string `json:"evento_id"`
	AsientoID   string `json:"asiento_id"`
	CompradorID string `json:"comprador_id"`
}

func (ReservaExpiradaEvento) Topic() string           { return "ReservaExpirada" }
func (e ReservaExpiradaEvento) Key() string           { return e.AsientoID }
func (e ReservaExpiradaEvento) Meta() kernel.Metadata { return e.Metadata }
