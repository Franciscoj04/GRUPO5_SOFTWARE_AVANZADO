// Package bootstrap es la raíz de composición: único lugar que conoce las implementaciones
// concretas y conecta puertos con adaptadores. Los módulos no se importan entre sí salvo
// por los gateways de Órdenes.
package bootstrap

import (
	"context"
	"database/sql"
	"time"

	"google.golang.org/grpc"

	"ticketera/gen/ticketerav1"
	catgrpc "ticketera/internal/catalog/adapters/grpc"
	catpg "ticketera/internal/catalog/adapters/postgres"
	catapp "ticketera/internal/catalog/app"
	invgrpc "ticketera/internal/inventory/adapters/grpc"
	invjob "ticketera/internal/inventory/adapters/job"
	invpg "ticketera/internal/inventory/adapters/postgres"
	invapp "ticketera/internal/inventory/app"
	ordgw "ticketera/internal/orders/adapters/gateways"
	ordgrpc "ticketera/internal/orders/adapters/grpc"
	ordkafka "ticketera/internal/orders/adapters/kafka"
	ordpg "ticketera/internal/orders/adapters/postgres"
	ordapp "ticketera/internal/orders/app"
)

// Servidor implementa el servicio gRPC delegando cada RPC en el módulo dueño.
type Servidor struct {
	ticketerav1.UnimplementedTicketeraServiceServer
	catalogo   *catgrpc.Handler
	inventario *invgrpc.Handler
	ordenes    *ordgrpc.Handler
}

func (s *Servidor) ListarEventos(ctx context.Context, r *ticketerav1.ListarEventosRequest) (*ticketerav1.ListarEventosResponse, error) {
	return s.catalogo.ListarEventos(ctx, r)
}
func (s *Servidor) ObtenerDisponibilidad(ctx context.Context, r *ticketerav1.ObtenerDisponibilidadRequest) (*ticketerav1.ObtenerDisponibilidadResponse, error) {
	return s.inventario.ObtenerDisponibilidad(ctx, r)
}
func (s *Servidor) ReservarAsiento(ctx context.Context, r *ticketerav1.ReservarAsientoRequest) (*ticketerav1.ReservarAsientoResponse, error) {
	return s.inventario.ReservarAsiento(ctx, r)
}
func (s *Servidor) CrearOrden(ctx context.Context, r *ticketerav1.CrearOrdenRequest) (*ticketerav1.CrearOrdenResponse, error) {
	return s.ordenes.CrearOrden(ctx, r)
}
func (s *Servidor) ConsultarOrden(ctx context.Context, r *ticketerav1.ConsultarOrdenRequest) (*ticketerav1.ConsultarOrdenResponse, error) {
	return s.ordenes.ConsultarOrden(ctx, r)
}

// Aplicacion agrupa los servicios de aplicación para que la Saga (Fase E) y los jobs los usen.
type Aplicacion struct {
	Catalogo   *catapp.Service
	Inventario *invapp.Service
	Ordenes    *ordapp.Service
}

// Registrar construye los tres módulos, registra el servicio gRPC y devuelve la aplicación.
func Registrar(s *grpc.Server, db *sql.DB) *Aplicacion {
	catalogo := catapp.NewService(catpg.NewRepo(db))
	inventario := invapp.NewService(invpg.NewLectura(db), invpg.NewUnitOfWork(db))
	ordenes := ordapp.NewService(ordpg.NewLectura(db), ordpg.NewUnitOfWork(db),
		ordgw.NewInventario(inventario), ordgw.NewCatalogo(catalogo))

	ticketerav1.RegisterTicketeraServiceServer(s, &Servidor{
		catalogo:   catgrpc.NewHandler(catalogo),
		inventario: invgrpc.NewHandler(inventario),
		ordenes:    ordgrpc.NewHandler(ordenes),
	})
	return &Aplicacion{Catalogo: catalogo, Inventario: inventario, Ordenes: ordenes}
}

// IniciarJobs lanza los procesos en segundo plano; terminan al cancelarse ctx.
func (a *Aplicacion) IniciarJobs(ctx context.Context, kafkaBrokers string, dec ordkafka.Decodificador) {
	go invjob.Expirador(ctx, a.Inventario, 5*time.Second)
	// Orquestador de la Saga: escucha los eventos de Pagos, Notificaciones e Inventario.
	// El último parámetro (nil) es el puerto opcional de deduplicación con Redis.
	ordkafka.NewConsumidor(a.Ordenes, kafkaBrokers, dec, nil).Iniciar(ctx)
}
