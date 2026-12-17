package grpc

import (
	"context"
	"errors"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"

	"ticketera/gen/ticketerav1"
	"ticketera/internal/platform/resilience"
)

type PublicClient struct {
	client ticketerav1.TicketeraServiceClient
}

func NewPublicClient(target string) (*PublicClient, *grpc.ClientConn, error) {
	if target == "" {
		return nil, nil, errors.New("destino gRPC de Inventario vacío")
	}
	conn, err := grpc.NewClient(target, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return nil, nil, err
	}
	return &PublicClient{client: ticketerav1.NewTicketeraServiceClient(conn)}, conn, nil
}

func (c *PublicClient) ObtenerDisponibilidad(ctx context.Context, req *ticketerav1.ObtenerDisponibilidadRequest) (*ticketerav1.ObtenerDisponibilidadResponse, error) {
	ctx = forwardIdentityMetadata(ctx)
	var response *ticketerav1.ObtenerDisponibilidadResponse
	err := resilience.Do(ctx, 3*time.Second, 900*time.Millisecond, 3, true, func(callCtx context.Context) error {
		var err error
		response, err = c.client.ObtenerDisponibilidad(callCtx, req)
		return err
	})
	return response, err
}

func (c *PublicClient) ReservarAsiento(ctx context.Context, req *ticketerav1.ReservarAsientoRequest) (*ticketerav1.ReservarAsientoResponse, error) {
	ctx = forwardIdentityMetadata(ctx)
	var response *ticketerav1.ReservarAsientoResponse
	err := resilience.Do(ctx, 3*time.Second, 900*time.Millisecond, 3, req.GetIdempotencyKey() != "", func(callCtx context.Context) error {
		var err error
		response, err = c.client.ReservarAsiento(callCtx, req)
		return err
	})
	return response, err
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
