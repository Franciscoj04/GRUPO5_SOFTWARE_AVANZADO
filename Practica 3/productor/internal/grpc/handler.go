package grpc

import (
	"context"
	"fmt"
	"strings"

	productorv1 "ticketera-productor/gen/productorv1"
	"ticketera-productor/internal/service"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type Handler struct {
	productorv1.UnimplementedProductorServiceServer
	service *service.Service
}

func NewHandler(service *service.Service) *Handler {
	return &Handler{service: service}
}

func (h *Handler) CrearOrden(ctx context.Context, request *productorv1.CrearOrdenRequest) (*productorv1.CrearOrdenResponse, error) {
	if request == nil {
		return nil, status.Error(codes.InvalidArgument, "solicitud vacía")
	}
	result, err := h.service.CrearOrden(ctx, service.CreateOrderInput{
		OrderID:        request.GetOrdenId(),
		Seat:           request.GetAsiento(),
		Amount:         request.GetMonto(),
		Currency:       request.GetMoneda(),
		IdempotencyKey: request.GetIdempotencyKey(),
		Date:           request.GetFecha(),
		PaymentMethod:  request.GetMetodoPago(),
	})
	if err != nil {
		if strings.Contains(err.Error(), "obligatorio") || strings.Contains(err.Error(), "monto") || strings.Contains(err.Error(), "moneda") {
			return nil, status.Error(codes.InvalidArgument, err.Error())
		}
		return nil, status.Error(codes.Unavailable, fmt.Sprintf("no se pudo publicar la orden: %v", err))
	}
	return &productorv1.CrearOrdenResponse{
		OrdenId:        result.OrderID,
		EventoId:       result.EventID,
		IdempotencyKey: result.IdempotencyKey,
		Topico:         result.Topic,
		Particion:      result.Partition,
		Offset:         result.Offset,
		SchemaVersion:  result.SchemaVersion,
	}, nil
}
