package grpc

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"go.opentelemetry.io/otel/trace"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"ticketera/gen/ticketerav1"
	"ticketera/internal/orders/app"
	"ticketera/internal/orders/domain"
	"ticketera/internal/shared/kernel"
)

type Handler struct{ svc *app.Service }

func NewHandler(svc *app.Service) *Handler { return &Handler{svc: svc} }

func (h *Handler) CrearOrden(ctx context.Context, req *ticketerav1.CrearOrdenRequest) (*ticketerav1.CrearOrdenResponse, error) {
	comprador := kernel.CompradorID(ctx)
	if comprador == "" {
		return nil, status.Error(codes.Unauthenticated, "no se pudo identificar al comprador")
	}
	o, err := h.svc.CrearOrden(ctx, app.CrearOrdenCmd{
		ReservaID: req.GetReservaId(), CompradorID: comprador,
		MetodoPago: req.GetMetodoPago(), IdempotencyKey: req.GetIdempotencyKey(),
	})
	if err != nil {
		return nil, aStatus(ctx, err)
	}
	return &ticketerav1.CrearOrdenResponse{Orden: aPB(o)}, nil
}

func (h *Handler) ConsultarOrden(ctx context.Context, req *ticketerav1.ConsultarOrdenRequest) (*ticketerav1.ConsultarOrdenResponse, error) {
	o, err := h.svc.ConsultarOrden(ctx, req.GetOrdenId(), kernel.CompradorID(ctx))
	if err != nil {
		return nil, aStatus(ctx, err)
	}
	return &ticketerav1.ConsultarOrdenResponse{Orden: aPB(o)}, nil
}

func aPB(o domain.Orden) *ticketerav1.Orden {
	return &ticketerav1.Orden{
		OrdenId: o.ID, ReservaId: o.ReservaID, EventoId: o.EventoID, AsientoId: o.AsientoID,
		CompradorId: o.CompradorID, Estado: string(o.Estado), MontoCentavos: o.MontoCentavos, Moneda: o.Moneda,
		MotivoCancelacion: o.MotivoCancelacion, CodigoQr: o.CodigoQR,
		CreadaEn: o.CreadaEn.UTC().Format(time.RFC3339),
	}
}

func aStatus(ctx context.Context, err error) error {
	switch {
	case errors.Is(err, domain.ErrDatosInvalidos), errors.Is(err, domain.ErrMetodoPagoInvalido):
		return status.Error(codes.InvalidArgument, err.Error())
	case errors.Is(err, domain.ErrReservaNoEncontrada), errors.Is(err, domain.ErrOrdenNoEncontrada):
		return status.Error(codes.NotFound, err.Error())
	case errors.Is(err, domain.ErrReservaAjena):
		return status.Error(codes.PermissionDenied, err.Error())
	case errors.Is(err, domain.ErrReservaNoVigente), errors.Is(err, domain.ErrReservaYaTieneOrden),
		errors.Is(err, domain.ErrTransicionInvalida):
		return status.Error(codes.FailedPrecondition, err.Error())
	case errors.Is(ctx.Err(), context.DeadlineExceeded):
		return status.Error(codes.DeadlineExceeded, "deadline agotado")
	default:
		slog.Error("error interno en órdenes", "error", err,
			"correlation_id", ctx.Value("correlation_id"), "trace_id", trace.SpanContextFromContext(ctx).TraceID().String())
		return status.Error(codes.Internal, "error interno")
	}
}
