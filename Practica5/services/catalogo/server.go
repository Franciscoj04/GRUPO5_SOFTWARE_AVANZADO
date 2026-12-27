package main

import (
	"context"

	"catalogo/pb"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/health"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/reflection"
	"google.golang.org/grpc/status"
)

const serviceName = "ticketera.catalogo.v1.CatalogoService"

type catalogo struct {
	pb.UnimplementedCatalogoServiceServer
	boletos []*pb.Boleto
}

func newCatalogo() *catalogo {
	return &catalogo{boletos: []*pb.Boleto{
		{Id: "B-001", Evento: "Concierto de Fin de Año", PrecioCentavos: 25000, Disponibles: 100},
		{Id: "B-002", Evento: "Clásico de Fútbol", PrecioCentavos: 15000, Disponibles: 945},
	}}
}

func (c *catalogo) ObtenerBoleto(_ context.Context, req *pb.ObtenerBoletoRequest) (*pb.ObtenerBoletoResponse, error) {
	if req.GetId() == "" {
		return nil, status.Error(codes.InvalidArgument, "el id es obligatorio")
	}
	for _, b := range c.boletos {
		if b.GetId() == req.GetId() {
			return &pb.ObtenerBoletoResponse{Boleto: b}, nil
		}
	}
	return nil, status.Errorf(codes.NotFound, "boleto %s no existe", req.GetId())
}

func (c *catalogo) ListarBoletos(_ context.Context, _ *pb.ListarBoletosRequest) (*pb.ListarBoletosResponse, error) {
	return &pb.ListarBoletosResponse{Boletos: c.boletos}, nil
}

func newServer(forceUnhealthy bool) (*grpc.Server, *health.Server) {
	s := grpc.NewServer()
	pb.RegisterCatalogoServiceServer(s, newCatalogo())

	state := healthpb.HealthCheckResponse_SERVING
	if forceUnhealthy {
		state = healthpb.HealthCheckResponse_NOT_SERVING
	}
	hs := health.NewServer()
	hs.SetServingStatus("", state)
	hs.SetServingStatus(serviceName, state)
	healthpb.RegisterHealthServer(s, hs)

	reflection.Register(s)
	return s, hs
}
