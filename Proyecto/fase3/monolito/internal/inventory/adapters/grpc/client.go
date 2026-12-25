package grpc

import (
"context"
"errors"
"time"

"google.golang.org/grpc"
"go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc"
"google.golang.org/grpc/codes"
"google.golang.org/grpc/credentials/insecure"
"google.golang.org/grpc/metadata"
"google.golang.org/grpc/status"

"ticketera/gen/ticketerav1"
"ticketera/internal/platform/resilience"
)

type PublicClient struct {
client   ticketerav1.TicketeraServiceClient
breaker  *resilience.CircuitBreaker
bulkhead *resilience.Bulkhead
}

func NewPublicClient(target string) (*PublicClient, *grpc.ClientConn, error) {
if target == "" {
return nil, nil, errors.New("destino gRPC de Inventario vacío")
}
conn, err := grpc.NewClient(target, grpc.WithTransportCredentials(insecure.NewCredentials()),
	grpc.WithStatsHandler(otelgrpc.NewClientHandler()))
if err != nil {
return nil, nil, err
}
return &PublicClient{
client:   ticketerav1.NewTicketeraServiceClient(conn),
breaker:  resilience.NewCircuitBreaker("inventory-public", 5, 10*time.Second),
bulkhead: resilience.NewBulkhead("inventory-public", 64),
}, conn, nil
}

func (c *PublicClient) ObtenerDisponibilidad(ctx context.Context, req *ticketerav1.ObtenerDisponibilidadRequest) (*ticketerav1.ObtenerDisponibilidadResponse, error) {
ctx = forwardIdentityMetadata(ctx)
var response *ticketerav1.ObtenerDisponibilidadResponse
err := resilience.Execute(ctx, c.bulkhead, c.breaker, 3*time.Second, 900*time.Millisecond, 3, true, func(callCtx context.Context) error {
var err error
response, err = c.client.ObtenerDisponibilidad(callCtx, req)
return err
})
return response, toGRPCError(err)
}

func (c *PublicClient) ReservarAsiento(ctx context.Context, req *ticketerav1.ReservarAsientoRequest) (*ticketerav1.ReservarAsientoResponse, error) {
ctx = forwardIdentityMetadata(ctx)
var response *ticketerav1.ReservarAsientoResponse
err := resilience.Execute(ctx, c.bulkhead, c.breaker, 3*time.Second, 900*time.Millisecond, 3, req.GetIdempotencyKey() != "", func(callCtx context.Context) error {
var err error
response, err = c.client.ReservarAsiento(callCtx, req)
return err
})
return response, toGRPCError(err)
}

func toGRPCError(err error) error {
if errors.Is(err, resilience.ErrCircuitOpen) {
return status.Error(codes.Unavailable, err.Error())
}
if errors.Is(err, resilience.ErrBulkheadFull) {
return status.Error(codes.ResourceExhausted, err.Error())
}
return err
}

func forwardIdentityMetadata(ctx context.Context) context.Context {
outgoing := metadata.MD{}
if incoming, ok := metadata.FromIncomingContext(ctx); ok {
for _, key := range []string{"authorization", "correlation_id"} {
if values := incoming.Get(key); len(values) > 0 {
outgoing.Set(key, values...)
}
}
}
if existing, ok := metadata.FromOutgoingContext(ctx); ok {
outgoing = metadata.Join(outgoing, existing)
}
return metadata.NewOutgoingContext(ctx, outgoing)
}
