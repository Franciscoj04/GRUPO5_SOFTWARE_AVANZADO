package domain

import (
	"errors"
	"time"
)

// TTLReserva es la vida de una reserva temporal (requisito del enunciado: 10 minutos).
const TTLReserva = 10 * time.Minute

type EstadoAsiento string

const (
	AsientoLibre     EstadoAsiento = "LIBRE"
	AsientoReservado EstadoAsiento = "RESERVADO"
	AsientoVendido   EstadoAsiento = "VENDIDO"
)

type EstadoReserva string

const (
	ReservaActiva     EstadoReserva = "ACTIVA"
	ReservaConfirmada EstadoReserva = "CONFIRMADA"
	ReservaLiberada   EstadoReserva = "LIBERADA"
	ReservaExpirada   EstadoReserva = "EXPIRADA"
)

var (
	ErrDatosInvalidos      = errors.New("datos inválidos")
	ErrEventoNoEncontrado  = errors.New("evento sin inventario")
	ErrAsientoNoEncontrado = errors.New("asiento no encontrado")
	ErrAsientoNoDisponible = errors.New("el asiento ya no está disponible")
	ErrReservaNoEncontrada = errors.New("reserva no encontrada")
	ErrReservaNoActiva     = errors.New("la reserva no está activa")
)

type Asiento struct {
	ID       string
	EventoID string
	ZonaID   string
	Fila     string
	Numero   int
	Estado   EstadoAsiento
}

type ResumenZona struct {
	ZonaID                       string
	Libres, Reservados, Vendidos int
}

type Reserva struct {
	ID             string
	EventoID       string
	AsientoID      string
	ZonaID         string
	CompradorID    string
	IdempotencyKey string
	Estado         EstadoReserva
	CreadaEn       time.Time
	ExpiraEn       time.Time
}

func NuevaReserva(id, eventoID, asientoID, zonaID, compradorID, idempotencyKey string, ahora time.Time) (Reserva, error) {
	if id == "" || eventoID == "" || asientoID == "" || compradorID == "" {
		return Reserva{}, ErrDatosInvalidos
	}
	return Reserva{
		ID: id, EventoID: eventoID, AsientoID: asientoID, ZonaID: zonaID,
		CompradorID: compradorID, IdempotencyKey: idempotencyKey,
		Estado: ReservaActiva, CreadaEn: ahora.UTC(), ExpiraEn: ahora.UTC().Add(TTLReserva),
	}, nil
}

func (r Reserva) Vencida(ahora time.Time) bool { return !ahora.Before(r.ExpiraEn) }

func (r *Reserva) Confirmar() error {
	if r.Estado != ReservaActiva {
		return ErrReservaNoActiva
	}
	r.Estado = ReservaConfirmada
	return nil
}

func (r *Reserva) Liberar() error {
	if r.Estado != ReservaActiva {
		return ErrReservaNoActiva
	}
	r.Estado = ReservaLiberada
	return nil
}

func (r *Reserva) Expirar() error {
	if r.Estado != ReservaActiva {
		return ErrReservaNoActiva
	}
	r.Estado = ReservaExpirada
	return nil
}
