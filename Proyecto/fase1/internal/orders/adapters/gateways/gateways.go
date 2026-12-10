// Package gateways implementa los puertos de salida de Órdenes hacia Inventario y Catálogo.
// Es el único lugar de Órdenes que conoce a esos módulos (traduce sus tipos y errores).
package gateways

import (
	"context"
	"errors"

	catapp "ticketera/internal/catalog/app"
	catdom "ticketera/internal/catalog/domain"
	invapp "ticketera/internal/inventory/app"
	invdom "ticketera/internal/inventory/domain"
	"ticketera/internal/orders/app"
	"ticketera/internal/orders/domain"
)

type Inventario struct{ svc *invapp.Service }

func NewInventario(svc *invapp.Service) *Inventario { return &Inventario{svc: svc} }

func (g *Inventario) ObtenerReserva(ctx context.Context, id string) (app.ReservaInfo, error) {
	r, err := g.svc.ObtenerReserva(ctx, id)
	if errors.Is(err, invdom.ErrReservaNoEncontrada) {
		return app.ReservaInfo{}, domain.ErrReservaNoEncontrada
	}
	if errors.Is(err, invdom.ErrDatosInvalidos) {
		return app.ReservaInfo{}, domain.ErrDatosInvalidos
	}
	if err != nil {
		return app.ReservaInfo{}, err
	}
	return app.ReservaInfo{
		ReservaID: r.ID, EventoID: r.EventoID, AsientoID: r.AsientoID, ZonaID: r.ZonaID,
		CompradorID: r.CompradorID, Activa: r.Estado == invdom.ReservaActiva, ExpiraEn: r.ExpiraEn,
	}, nil
}

func (g *Inventario) ConfirmarReserva(ctx context.Context, id string) error {
	return traducir(g.svc.ConfirmarReserva(ctx, id))
}

func (g *Inventario) LiberarReserva(ctx context.Context, id string) error {
	return traducir(g.svc.LiberarReserva(ctx, id))
}

func traducir(err error) error {
	switch {
	case errors.Is(err, invdom.ErrReservaNoActiva):
		return domain.ErrReservaNoVigente
	case errors.Is(err, invdom.ErrReservaNoEncontrada):
		return domain.ErrReservaNoEncontrada
	}
	return err
}

type Catalogo struct{ svc *catapp.Service }

func NewCatalogo(svc *catapp.Service) *Catalogo { return &Catalogo{svc: svc} }

func (g *Catalogo) PrecioZona(ctx context.Context, eventoID, zonaID string) (int64, string, error) {
	p, m, err := g.svc.PrecioZona(ctx, eventoID, zonaID)
	if errors.Is(err, catdom.ErrEventoCancelado) {
		return 0, "", domain.ErrReservaNoVigente
	}
	return p, m, err
}
