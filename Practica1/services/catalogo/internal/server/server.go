// Package server implementa CatalogoService. No comprueba roles: eso lo hace el interceptor.
package server

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	pb "ticketera/catalogo/gen/catalogov1"
	"ticketera/catalogo/internal/auth"
	"ticketera/catalogo/internal/store"
)

const layoutFecha = "2006-01-02"

type Server struct {
	pb.UnimplementedCatalogoServiceServer
	store *store.Store
}

func New(s *store.Store) *Server { return &Server{store: s} }

func (s *Server) ListarEventos(ctx context.Context, req *pb.ListarEventosRequest) (*pb.ListarEventosResponse, error) {
	evs, err := s.store.Listar(ctx, req.GetIncluirCancelados())
	if err != nil {
		return nil, toStatus(ctx, err)
	}
	out := &pb.ListarEventosResponse{Eventos: make([]*pb.Evento, 0, len(evs))}
	for _, e := range evs {
		out.Eventos = append(out.Eventos, toProto(e))
	}
	return out, nil
}

func (s *Server) ObtenerEvento(ctx context.Context, req *pb.ObtenerEventoRequest) (*pb.Evento, error) {
	e, err := s.store.Obtener(ctx, req.GetId())
	if err != nil {
		return nil, toStatus(ctx, err)
	}
	return toProto(e), nil
}

func (s *Server) CrearEvento(ctx context.Context, req *pb.CrearEventoRequest) (*pb.Evento, error) {
	fecha, err := time.Parse(layoutFecha, req.GetFecha())
	switch {
	case strings.TrimSpace(req.GetNombre()) == "":
		return nil, status.Error(codes.InvalidArgument, "nombre es obligatorio")
	case strings.TrimSpace(req.GetLugar()) == "":
		return nil, status.Error(codes.InvalidArgument, "lugar es obligatorio")
	case err != nil:
		return nil, status.Error(codes.InvalidArgument, "fecha debe tener formato YYYY-MM-DD")
	case req.GetPrecio() < 0:
		return nil, status.Error(codes.InvalidArgument, "precio no puede ser negativo")
	case req.GetCapacidad() <= 0:
		return nil, status.Error(codes.InvalidArgument, "capacidad debe ser mayor que 0")
	}
	creadoPor := "desconocido"
	if c, ok := auth.FromContext(ctx); ok {
		creadoPor = c.Usuario()
	}
	e, err := s.store.Crear(ctx, &store.Evento{
		Nombre: req.GetNombre(), Descripcion: req.GetDescripcion(), Fecha: fecha, Lugar: req.GetLugar(),
		Precio: req.GetPrecio(), Capacidad: req.GetCapacidad(), CreadoPor: creadoPor,
	})
	if err != nil {
		return nil, toStatus(ctx, err)
	}
	return toProto(e), nil
}

func (s *Server) CancelarEvento(ctx context.Context, req *pb.CancelarEventoRequest) (*pb.Evento, error) {
	e, err := s.store.Cancelar(ctx, req.GetId())
	if err != nil {
		return nil, toStatus(ctx, err)
	}
	return toProto(e), nil
}

func toProto(e *store.Evento) *pb.Evento {
	estado := pb.EstadoEvento_ESTADO_EVENTO_ACTIVO
	if e.Estado == "CANCELADO" {
		estado = pb.EstadoEvento_ESTADO_EVENTO_CANCELADO
	}
	return &pb.Evento{
		Id: e.ID, Nombre: e.Nombre, Descripcion: e.Descripcion, Fecha: e.Fecha.Format(layoutFecha),
		Lugar: e.Lugar, Precio: e.Precio, Capacidad: e.Capacidad, Estado: estado, CreadoPor: e.CreadoPor,
	}
}

// toStatus convierte errores internos en codigos gRPC.
// Si el deadline del cliente se agoto responde DEADLINE_EXCEEDED.
func toStatus(ctx context.Context, err error) error {
	switch {
	case errors.Is(err, context.DeadlineExceeded) || errors.Is(ctx.Err(), context.DeadlineExceeded) || vencio(ctx):
		slog.Warn("deadline del cliente agotado, consulta cancelada")
		return status.Error(codes.DeadlineExceeded, "se agoto el deadline")
	case errors.Is(err, context.Canceled) || errors.Is(ctx.Err(), context.Canceled):
		return status.Error(codes.Canceled, "la llamada fue cancelada")
	case errors.Is(err, store.ErrNotFound):
		return status.Error(codes.NotFound, err.Error())
	case errors.Is(err, store.ErrYaCancelado):
		return status.Error(codes.FailedPrecondition, err.Error())
	}
	slog.Error("error interno", "error", err)
	return status.Error(codes.Internal, "error interno")
}

// vencio indica si el deadline recibido del cliente ya pasó (aunque el contexto
// figure como "canceled" porque el cliente cerró el stream al agotarse).
func vencio(ctx context.Context) bool {
	d, ok := ctx.Deadline()
	return ok && !time.Now().Before(d)
}
