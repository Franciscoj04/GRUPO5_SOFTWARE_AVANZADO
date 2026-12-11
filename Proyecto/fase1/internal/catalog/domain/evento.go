package domain

import "errors"

type EstadoEvento string

const (
	EventoProgramado EstadoEvento = "PROGRAMADO"
	EventoCancelado  EstadoEvento = "CANCELADO"
)

var (
	ErrEventoNoEncontrado = errors.New("evento no encontrado")
	ErrZonaNoEncontrada   = errors.New("zona no encontrada")
	ErrEventoCancelado    = errors.New("evento cancelado")
	ErrDatosInvalidos     = errors.New("datos inválidos")
)

type Zona struct {
	ID             string
	Nombre         string
	PrecioCentavos int64
	Capacidad      int
}

type Evento struct {
	ID          string
	Nombre      string
	Descripcion string
	Lugar       string
	Fecha       string // RFC 3339
	Estado      EstadoEvento
	Moneda      string
	Zonas       []Zona
}

func (e Evento) Zona(id string) (Zona, bool) {
	for _, z := range e.Zonas {
		if z.ID == id {
			return z, true
		}
	}
	return Zona{}, false
}
