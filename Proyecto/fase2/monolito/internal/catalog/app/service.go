package app

import (
	"context"

	"ticketera/internal/catalog/domain"
	"ticketera/internal/shared/kernel"
)

// Repositorio es el puerto de salida de persistencia del Catálogo.
type Repositorio interface {
	ListarEventos(ctx context.Context, incluirCancelados bool) ([]domain.Evento, error)
	ObtenerEvento(ctx context.Context, id string) (domain.Evento, error)
}

type Service struct{ repo Repositorio }

func NewService(repo Repositorio) *Service { return &Service{repo: repo} }

func (s *Service) ListarEventos(ctx context.Context, incluirCancelados bool) ([]domain.Evento, error) {
	return s.repo.ListarEventos(ctx, incluirCancelados)
}

func (s *Service) ObtenerEvento(ctx context.Context, id string) (domain.Evento, error) {
	if !kernel.EsUUID(id) {
		return domain.Evento{}, domain.ErrDatosInvalidos
	}
	return s.repo.ObtenerEvento(ctx, id)
}

// PrecioZona lo consumen otros módulos (Órdenes) a través de su propio puerto/adaptador.
func (s *Service) PrecioZona(ctx context.Context, eventoID, zonaID string) (int64, string, error) {
	ev, err := s.ObtenerEvento(ctx, eventoID)
	if err != nil {
		return 0, "", err
	}
	if ev.Estado == domain.EventoCancelado {
		return 0, "", domain.ErrEventoCancelado
	}
	z, ok := ev.Zona(zonaID)
	if !ok {
		return 0, "", domain.ErrZonaNoEncontrada
	}
	return z.PrecioCentavos, ev.Moneda, nil
}
