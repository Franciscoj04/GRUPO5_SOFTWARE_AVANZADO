package server

import (
	"context"
	"strings"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	eventospb "github.com/yoque/sa-practica2/services/go/internal/gen/eventospb"
	"github.com/yoque/sa-practica2/services/go/internal/store"
)

const listSize = 50

type Server struct {
	eventospb.UnimplementedEventoServiceServer
	store *store.Store
}

func New(events *store.Store) *Server {
	return &Server{store: events}
}

func (s *Server) ObtenerEvento(_ context.Context, request *eventospb.ObtenerEventoRequest) (*eventospb.Evento, error) {
	id := strings.TrimSpace(request.GetId())
	if id == "" {
		return nil, status.Error(codes.InvalidArgument, "id es obligatorio")
	}

	event, ok := s.store.FindByID(id)
	if !ok {
		return nil, status.Errorf(codes.NotFound, "evento %q no encontrado", id)
	}
	return event, nil
}

func (s *Server) ListarEventos(_ context.Context, _ *eventospb.ListarEventosRequest) (*eventospb.ListarEventosResponse, error) {
	events := s.store.First(listSize)
	if len(events) != listSize {
		return nil, status.Errorf(codes.FailedPrecondition, "el catálogo debe contener al menos %d eventos", listSize)
	}

	return &eventospb.ListarEventosResponse{
		Eventos: events,
		Total:   int32(len(events)),
	}, nil
}
