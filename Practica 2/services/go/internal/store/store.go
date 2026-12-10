package store

import (
	"encoding/json"
	"fmt"
	"os"
	"time"

	eventospb "github.com/yoque/sa-practica2/services/go/internal/gen/eventospb"
)

const expectedEventCount = 1000

type eventRecord struct {
	ID         string  `json:"id"`
	Nombre     string  `json:"nombre"`
	Artista    string  `json:"artista"`
	Lugar      string  `json:"lugar"`
	Ciudad     string  `json:"ciudad"`
	Fecha      string  `json:"fecha"`
	Categoria  string  `json:"categoria"`
	Precio     float64 `json:"precio"`
	Capacidad  int32   `json:"capacidad"`
	Disponible bool    `json:"disponible"`
}

// Store mantiene los eventos en memoria y conserva el orden del JSON para que
// ListarEventos entregue exactamente la misma respuesta en cada lenguaje.
type Store struct {
	byID    map[string]*eventospb.Evento
	ordered []*eventospb.Evento
}

// Load valida y carga el archivo común de 1,000 eventos.
func Load(path string) (*Store, error) {
	contents, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("leer %q: %w", path, err)
	}

	var records []eventRecord
	if err := json.Unmarshal(contents, &records); err != nil {
		return nil, fmt.Errorf("decodificar JSON: %w", err)
	}
	if len(records) != expectedEventCount {
		return nil, fmt.Errorf("se esperaban %d eventos y se recibieron %d", expectedEventCount, len(records))
	}

	byID := make(map[string]*eventospb.Evento, len(records))
	ordered := make([]*eventospb.Evento, 0, len(records))
	for index, record := range records {
		if err := validateRecord(record); err != nil {
			return nil, fmt.Errorf("evento %d: %w", index, err)
		}
		if _, exists := byID[record.ID]; exists {
			return nil, fmt.Errorf("evento %q repetido", record.ID)
		}

		event := &eventospb.Evento{
			Id:         record.ID,
			Nombre:     record.Nombre,
			Artista:    record.Artista,
			Lugar:      record.Lugar,
			Ciudad:     record.Ciudad,
			Fecha:      record.Fecha,
			Categoria:  record.Categoria,
			Precio:     record.Precio,
			Capacidad:  record.Capacidad,
			Disponible: record.Disponible,
		}
		byID[record.ID] = event
		ordered = append(ordered, event)
	}

	return &Store{byID: byID, ordered: ordered}, nil
}

func validateRecord(record eventRecord) error {
	if record.ID == "" || record.Nombre == "" || record.Artista == "" || record.Lugar == "" || record.Ciudad == "" || record.Categoria == "" {
		return fmt.Errorf("los campos de identidad y descripción son obligatorios")
	}
	if _, err := time.Parse(time.RFC3339, record.Fecha); err != nil {
		return fmt.Errorf("fecha %q no está en RFC3339: %w", record.Fecha, err)
	}
	if record.Precio < 0 {
		return fmt.Errorf("el precio no puede ser negativo")
	}
	if record.Capacidad <= 0 {
		return fmt.Errorf("la capacidad debe ser positiva")
	}
	return nil
}

func (s *Store) Len() int {
	return len(s.ordered)
}

func (s *Store) FindByID(id string) (*eventospb.Evento, bool) {
	event, ok := s.byID[id]
	return event, ok
}

func (s *Store) First(count int) []*eventospb.Evento {
	if count > len(s.ordered) {
		count = len(s.ordered)
	}
	return s.ordered[:count]
}
