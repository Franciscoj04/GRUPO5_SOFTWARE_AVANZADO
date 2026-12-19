package gateways

import (
"context"
"errors"
"time"

"google.golang.org/grpc/codes"
"google.golang.org/grpc/metadata"
"google.golang.org/grpc/status"

"ticketera/gen/ticketerav1"
"ticketera/internal/orders/app"
"ticketera/internal/orders/domain"
"ticketera/internal/platform/resilience"
"ticketera/internal/shared/kernel"
)

type InventarioGRPC struct {
client   ticketerav1.InventoryServiceClient
token    string
breaker  *resilience.CircuitBreaker
bulkhead *resilience.Bulkhead
}

func NewInventarioGRPC(client ticketerav1.InventoryServiceClient, token string) (*InventarioGRPC, error) {
if client == nil {
return nil, errors.New("cliente gRPC de Inventario requerido")
}
if token == "" {
return nil, errors.New("INVENTORY_INTERNAL_TOKEN requerido para la Saga remota")
}
return &InventarioGRPC{
client:   client,
token:    token,
breaker:  resilience.NewCircuitBreaker("inventory-saga", 5, 10*time.Second),
bulkhead: resilience.NewBulkhead("inventory-saga", 32),
}, nil
}

func (g *InventarioGRPC) ObtenerReserva(ctx context.Context, id string) (app.ReservaInfo, error) {
ctx = g.internalContext(ctx)
var response *ticketerav1.ObtenerReservaResponse
err := resilience.Execute(ctx, g.bulkhead, g.breaker, 3*time.Second, 900*time.Millisecond, 3, true, func(callCtx context.Context) error {
var err error
response, err = g.client.ObtenerReserva(callCtx, &ticketerav1.ObtenerReservaRequest{ReservaId: id})
return err
})
if err != nil {
return app.ReservaInfo{}, translateInventoryError(err)
}
expiraEn, err := time.Parse(time.RFC3339, response.GetExpiraEn())
if err != nil {
return app.ReservaInfo{}, errors.New("Inventario devolvió expira_en inválido")
}
return app.ReservaInfo{
ReservaID: response.GetReservaId(), EventoID: response.GetEventoId(),
AsientoID: response.GetAsientoId(), ZonaID: response.GetZonaId(),
CompradorID: response.GetCompradorId(), Activa: response.GetEstado() == "ACTIVA",
ExpiraEn: expiraEn,
}, nil
}

func (g *InventarioGRPC) ConfirmarReserva(ctx context.Context, id string) error {
ctx = g.internalContext(ctx)
err := resilience.Execute(ctx, g.bulkhead, g.breaker, 3*time.Second, 900*time.Millisecond, 3, true, func(callCtx context.Context) error {
_, err := g.client.ConfirmarReserva(callCtx, &ticketerav1.ReservaCommandRequest{ReservaId: id})
return err
})
return translateInventoryError(err)
}

func (g *InventarioGRPC) LiberarReserva(ctx context.Context, id string) error {
ctx = g.internalContext(ctx)
err := resilience.Execute(ctx, g.bulkhead, g.breaker, 3*time.Second, 900*time.Millisecond, 3, true, func(callCtx context.Context) error {
_, err := g.client.LiberarReserva(callCtx, &ticketerav1.ReservaCommandRequest{ReservaId: id})
return err
})
return translateInventoryError(err)
}

func (g *InventarioGRPC) internalContext(ctx context.Context) context.Context {
md := metadata.Pairs("x-inventory-internal-token", g.token)
if correlationID := kernel.CorrelationID(ctx); correlationID != "" {
md.Set("correlation_id", correlationID)
}
if existing, ok := metadata.FromOutgoingContext(ctx); ok {
md = metadata.Join(md, existing)
}
return metadata.NewOutgoingContext(ctx, md)
}

func translateInventoryError(err error) error {
switch status.Code(err) {
case codes.NotFound:
return domain.ErrReservaNoEncontrada
case codes.FailedPrecondition:
return domain.ErrReservaNoVigente
case codes.InvalidArgument:
return domain.ErrDatosInvalidos
default:
return err
}
}
