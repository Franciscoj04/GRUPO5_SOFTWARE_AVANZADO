// Package gateways implementa los puertos de salida de Órdenes hacia Inventario y Catálogo.
// Es el único lugar de Órdenes que conoce a esos módulos (traduce sus tipos y errores).
package gateways

import (
	"context"
	"errors"

	catapp "ticketera/internal/catalog/app"
	catdom "ticketera/internal/catalog/domain"
	"ticketera/internal/orders/domain"
)

type Catalogo struct{ svc *catapp.Service }

func NewCatalogo(svc *catapp.Service) *Catalogo { return &Catalogo{svc: svc} }

func (g *Catalogo) PrecioZona(ctx context.Context, eventoID, zonaID string) (int64, string, error) {
	p, m, err := g.svc.PrecioZona(ctx, eventoID, zonaID)
	if errors.Is(err, catdom.ErrEventoCancelado) {
		return 0, "", domain.ErrReservaNoVigente
	}
	return p, m, err
}
