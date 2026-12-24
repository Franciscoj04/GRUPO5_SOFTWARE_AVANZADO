package grpc

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"ticketera/gen/ticketerav1"
	"ticketera/internal/notifications/app"
	"ticketera/internal/notifications/domain"
	"ticketera/internal/shared/kernel"
)

type Handler struct{ svc *app.Service }

func NewHandler(svc *app.Service) *Handler { return &Handler{svc: svc} }

func (h *Handler) ValidarBoleto(ctx context.Context, req *ticketerav1.ValidarBoletoRequest) (*ticketerav1.ValidarBoletoResponse, error) {
	v, err := h.svc.ValidarBoleto(ctx, req.GetContenidoQr(), kernel.CompradorID(ctx))
	log := slog.With("correlation_id", kernel.CorrelationID(ctx), "boleto_id", v.Boleto.ID)
	switch {
	case errors.Is(err, domain.ErrBoletoYaUsado):
		log.Warn("validacion rechazada", "motivo", "ya_usado")
		return nil, status.Errorf(codes.AlreadyExists, "boleto ya usado el %s", v.ValidadoEn.UTC().Format(time.RFC3339))
	case errors.Is(err, domain.ErrDatosInvalidos):
		log.Warn("validacion rechazada", "motivo", "qr_invalido")
		return nil, status.Error(codes.InvalidArgument, "codigo QR invalido")
	case errors.Is(err, domain.ErrBoletoNoEncontrado):
		log.Warn("validacion rechazada", "motivo", "no_encontrado")
		return nil, status.Error(codes.NotFound, err.Error())
	case err != nil:
		log.Error("validacion fallida", "error", err)
		return nil, status.Error(codes.Internal, "no se pudo validar el boleto")
	}
	log.Info("boleto validado")
	return &ticketerav1.ValidarBoletoResponse{
		BoletoId: v.Boleto.ID, OrdenId: v.Boleto.OrdenID, EventoId: v.Boleto.EventoID,
		AsientoId: v.Boleto.AsientoID, ValidadoEn: v.ValidadoEn.UTC().Format(time.RFC3339),
	}, nil
}
