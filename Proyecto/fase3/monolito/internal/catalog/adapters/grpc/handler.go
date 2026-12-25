package grpc

import (
	"context"
	"errors"
	"log/slog"

	"go.opentelemetry.io/otel/trace"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"ticketera/gen/ticketerav1"
	"ticketera/internal/catalog/app"
	"ticketera/internal/catalog/domain"
)

type Handler struct{ svc *app.Service }

func NewHandler(svc *app.Service) *Handler { return &Handler{svc: svc} }

func (h *Handler) ListarEventos(ctx context.Context, req *ticketerav1.ListarEventosRequest) (*ticketerav1.ListarEventosResponse, error) {
	eventos, err := h.svc.ListarEventos(ctx, req.GetIncluirCancelados())
	if err != nil {
		return nil, aStatus(ctx, err)
	}
	resp := &ticketerav1.ListarEventosResponse{}
	for _, e := range eventos {
		pb := &ticketerav1.Evento{
			EventoId: e.ID, Nombre: e.Nombre, Descripcion: e.Descripcion, Lugar: e.Lugar,
			Fecha: e.Fecha, Estado: string(e.Estado), Moneda: e.Moneda,
		}
		for _, z := range e.Zonas {
			pb.Zonas = append(pb.Zonas, &ticketerav1.Zona{
				ZonaId: z.ID, Nombre: z.Nombre, PrecioCentavos: z.PrecioCentavos, Capacidad: int32(z.Capacidad),
			})
		}
		resp.Eventos = append(resp.Eventos, pb)
	}
	return resp, nil
}

func aStatus(ctx context.Context, err error) error {
	switch {
	case errors.Is(err, domain.ErrEventoNoEncontrado), errors.Is(err, domain.ErrZonaNoEncontrada):
		return status.Error(codes.NotFound, err.Error())
	case errors.Is(err, domain.ErrDatosInvalidos):
		return status.Error(codes.InvalidArgument, err.Error())
	case errors.Is(err, domain.ErrEventoCancelado):
		return status.Error(codes.FailedPrecondition, err.Error())
	case errors.Is(ctx.Err(), context.DeadlineExceeded):
		return status.Error(codes.DeadlineExceeded, "deadline agotado")
	default:
		slog.Error("error interno en catálogo", "error", err,
			"correlation_id", ctx.Value("correlation_id"), "trace_id", trace.SpanContextFromContext(ctx).TraceID().String())
		return status.Error(codes.Internal, "error interno")
	}
}
