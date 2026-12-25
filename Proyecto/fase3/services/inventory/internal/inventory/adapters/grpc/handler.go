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
	"ticketera/internal/inventory/app"
	"ticketera/internal/inventory/domain"
	"ticketera/internal/shared/kernel"
)

type Handler struct{ svc *app.Service }

func NewHandler(svc *app.Service) *Handler { return &Handler{svc: svc} }

var estadoPB = map[domain.EstadoAsiento]ticketerav1.EstadoAsiento{
	domain.AsientoLibre:     ticketerav1.EstadoAsiento_LIBRE,
	domain.AsientoReservado: ticketerav1.EstadoAsiento_RESERVADO,
	domain.AsientoVendido:   ticketerav1.EstadoAsiento_VENDIDO,
}

func (h *Handler) ObtenerDisponibilidad(ctx context.Context, req *ticketerav1.ObtenerDisponibilidadRequest) (*ticketerav1.ObtenerDisponibilidadResponse, error) {
	resumen, asientos, err := h.svc.ObtenerDisponibilidad(ctx, req.GetEventoId(), req.GetZonaId(), req.GetSoloLibres())
	if err != nil {
		return nil, aStatus(ctx, err)
	}
	resp := &ticketerav1.ObtenerDisponibilidadResponse{EventoId: req.GetEventoId()}
	for _, z := range resumen {
		resp.Resumen = append(resp.Resumen, &ticketerav1.ResumenZona{
			ZonaId: z.ZonaID, Libres: int32(z.Libres), Reservados: int32(z.Reservados), Vendidos: int32(z.Vendidos),
		})
	}
	for _, a := range asientos {
		resp.Asientos = append(resp.Asientos, &ticketerav1.Asiento{
			AsientoId: a.ID, ZonaId: a.ZonaID, Fila: a.Fila, Numero: int32(a.Numero), Estado: estadoPB[a.Estado],
		})
	}
	return resp, nil
}

func (h *Handler) ReservarAsiento(ctx context.Context, req *ticketerav1.ReservarAsientoRequest) (*ticketerav1.ReservarAsientoResponse, error) {
	comprador := kernel.CompradorID(ctx)
	if comprador == "" {
		return nil, status.Error(codes.Unauthenticated, "no se pudo identificar al comprador")
	}
	r, err := h.svc.ReservarAsiento(ctx, app.ReservarCmd{
		EventoID: req.GetEventoId(), AsientoID: req.GetAsientoId(),
		CompradorID: comprador, IdempotencyKey: req.GetIdempotencyKey(),
	})
	if err != nil {
		return nil, aStatus(ctx, err)
	}
	return &ticketerav1.ReservarAsientoResponse{
		ReservaId: r.ID, EventoId: r.EventoID, AsientoId: r.AsientoID,
		ExpiraEn: r.ExpiraEn.UTC().Format(time.RFC3339),
	}, nil
}

func aStatus(ctx context.Context, err error) error {
	switch {
	case errors.Is(err, domain.ErrDatosInvalidos):
		return status.Error(codes.InvalidArgument, err.Error())
	case errors.Is(err, domain.ErrEventoNoEncontrado), errors.Is(err, domain.ErrAsientoNoEncontrado),
		errors.Is(err, domain.ErrReservaNoEncontrada):
		return status.Error(codes.NotFound, err.Error())
	case errors.Is(err, domain.ErrAsientoNoDisponible), errors.Is(err, domain.ErrReservaNoActiva):
		return status.Error(codes.FailedPrecondition, err.Error())
	case errors.Is(ctx.Err(), context.DeadlineExceeded):
		return status.Error(codes.DeadlineExceeded, "deadline agotado")
	default:
		slog.Error("error interno en inventario", "error", err,
			"correlation_id", ctx.Value("correlation_id"), "trace_id", trace.SpanContextFromContext(ctx).TraceID().String())
		return status.Error(codes.Internal, "error interno")
	}
}
