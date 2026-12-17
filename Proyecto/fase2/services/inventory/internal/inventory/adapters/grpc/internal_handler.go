package grpc

import (
	"context"
	"crypto/subtle"
	"strings"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"

	"ticketera/gen/ticketerav1"
	"ticketera/internal/inventory/app"
)

type InternalHandler struct {
	ticketerav1.UnimplementedInventoryServiceServer
	svc *app.Service
}

func NewInternalHandler(svc *app.Service) *InternalHandler {
	return &InternalHandler{svc: svc}
}

func (h *InternalHandler) ObtenerReserva(ctx context.Context, req *ticketerav1.ObtenerReservaRequest) (*ticketerav1.ObtenerReservaResponse, error) {
	r, err := h.svc.ObtenerReserva(ctx, req.GetReservaId())
	if err != nil {
		return nil, aStatus(ctx, err)
	}
	return &ticketerav1.ObtenerReservaResponse{
		ReservaId: r.ID, EventoId: r.EventoID, AsientoId: r.AsientoID, ZonaId: r.ZonaID,
		CompradorId: r.CompradorID, Estado: string(r.Estado), ExpiraEn: r.ExpiraEn.UTC().Format(time.RFC3339),
	}, nil
}

func (h *InternalHandler) ConfirmarReserva(ctx context.Context, req *ticketerav1.ReservaCommandRequest) (*ticketerav1.ReservaCommandResponse, error) {
	if err := h.svc.ConfirmarReserva(ctx, req.GetReservaId()); err != nil {
		return nil, aStatus(ctx, err)
	}
	return &ticketerav1.ReservaCommandResponse{}, nil
}

func (h *InternalHandler) LiberarReserva(ctx context.Context, req *ticketerav1.ReservaCommandRequest) (*ticketerav1.ReservaCommandResponse, error) {
	if err := h.svc.LiberarReserva(ctx, req.GetReservaId()); err != nil {
		return nil, aStatus(ctx, err)
	}
	return &ticketerav1.ReservaCommandResponse{}, nil
}

func InternalTokenInterceptor(token string) func(context.Context, any, *grpc.UnaryServerInfo, grpc.UnaryHandler) (any, error) {
	return func(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
		if !strings.HasPrefix(info.FullMethod, "/ticketera.InventoryService/") {
			return handler(ctx, req)
		}
		if token == "" {
			return nil, status.Error(codes.Unauthenticated, "autenticación interna no configurada")
		}
		md, ok := metadata.FromIncomingContext(ctx)
		if !ok {
			return nil, status.Error(codes.Unauthenticated, "metadata requerida")
		}
		values := md.Get("x-inventory-internal-token")
		if len(values) != 1 || subtle.ConstantTimeCompare([]byte(values[0]), []byte(token)) != 1 {
			return nil, status.Error(codes.Unauthenticated, "credencial interna inválida")
		}
		return handler(ctx, req)
	}
}
