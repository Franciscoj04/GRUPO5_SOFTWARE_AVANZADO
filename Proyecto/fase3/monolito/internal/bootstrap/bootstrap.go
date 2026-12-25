// Package bootstrap es la raíz de composición: único lugar que conoce las implementaciones
// concretas y conecta puertos con adaptadores. Los módulos no se importan entre sí salvo
// por los gateways de Órdenes.
// Fase 2: Inventario y Pagos fueron extraídos como microservicios independientes.
package bootstrap

import (
"context"
"database/sql"
"errors"
"os"
"time"

"google.golang.org/grpc"

"ticketera/gen/ticketerav1"
catgrpc "ticketera/internal/catalog/adapters/grpc"
catpg "ticketera/internal/catalog/adapters/postgres"
catapp "ticketera/internal/catalog/app"
invgrpc "ticketera/internal/inventory/adapters/grpc"
notgrpc "ticketera/internal/notifications/adapters/grpc"
notkafka "ticketera/internal/notifications/adapters/kafka"
notpg "ticketera/internal/notifications/adapters/postgres"
notapp "ticketera/internal/notifications/app"
ordgw "ticketera/internal/orders/adapters/gateways"
ordgrpc "ticketera/internal/orders/adapters/grpc"
ordkafka "ticketera/internal/orders/adapters/kafka"
ordpg "ticketera/internal/orders/adapters/postgres"
ordapp "ticketera/internal/orders/app"
"ticketera/internal/platform/idempotency"
)

// Servidor implementa el servicio gRPC delegando cada RPC en el módulo dueño.
type Servidor struct {
ticketerav1.UnimplementedTicketeraServiceServer
catalogo        *catgrpc.Handler
inventoryRemote *invgrpc.PublicClient
ordenes         *ordgrpc.Handler
entrada         *notgrpc.Handler
}

func (s *Servidor) ValidarBoleto(ctx context.Context, r *ticketerav1.ValidarBoletoRequest) (*ticketerav1.ValidarBoletoResponse, error) {
return s.entrada.ValidarBoleto(ctx, r)
}

func (s *Servidor) ListarEventos(ctx context.Context, r *ticketerav1.ListarEventosRequest) (*ticketerav1.ListarEventosResponse, error) {
return s.catalogo.ListarEventos(ctx, r)
}
func (s *Servidor) ObtenerDisponibilidad(ctx context.Context, r *ticketerav1.ObtenerDisponibilidadRequest) (*ticketerav1.ObtenerDisponibilidadResponse, error) {
return s.inventoryRemote.ObtenerDisponibilidad(ctx, r)
}
func (s *Servidor) ReservarAsiento(ctx context.Context, r *ticketerav1.ReservarAsientoRequest) (*ticketerav1.ReservarAsientoResponse, error) {
return s.inventoryRemote.ReservarAsiento(ctx, r)
}
func (s *Servidor) CrearOrden(ctx context.Context, r *ticketerav1.CrearOrdenRequest) (*ticketerav1.CrearOrdenResponse, error) {
return s.ordenes.CrearOrden(ctx, r)
}
func (s *Servidor) ConsultarOrden(ctx context.Context, r *ticketerav1.ConsultarOrdenRequest) (*ticketerav1.ConsultarOrdenResponse, error) {
return s.ordenes.ConsultarOrden(ctx, r)
}

// Aplicacion agrupa los servicios de aplicación activos dentro del monolito.
// Pagos corre como microservicio externo (fase2/services/payments) y consume OrdenCreada por Kafka.
type Aplicacion struct {
Catalogo       *catapp.Service
Ordenes        *ordapp.Service
Notificaciones *notapp.Service
inventoryConn  *grpc.ClientConn
}

func (a *Aplicacion) Close() error {
if a.inventoryConn == nil {
return nil
}
return a.inventoryConn.Close()
}

// Registrar conecta Órdenes con el servicio independiente de Inventario.
func Registrar(s *grpc.Server, db *sql.DB) (*Aplicacion, error) {
catalogo := catapp.NewService(catpg.NewRepo(db))
target := os.Getenv("INVENTORY_GRPC_TARGET")
if target == "" {
return nil, errors.New("INVENTORY_GRPC_TARGET es obligatorio: el monolito no accede a las tablas de Inventario")
}
qrSecret := os.Getenv("QR_SIGNING_SECRET")
if qrSecret == "" {
return nil, errors.New("QR_SIGNING_SECRET es obligatorio")
}
publicInventory, inventoryConn, err := invgrpc.NewPublicClient(target)
if err != nil {
return nil, err
}
reservations, err := ordgw.NewInventarioGRPC(
ticketerav1.NewInventoryServiceClient(inventoryConn),
os.Getenv("INVENTORY_INTERNAL_TOKEN"),
)
if err != nil {
_ = inventoryConn.Close()
return nil, err
}
ordenes := ordapp.NewService(ordpg.NewLectura(db), ordpg.NewUnitOfWork(db),
reservations, ordgw.NewCatalogo(catalogo))
notificaciones := notapp.NewService(notpg.NewUnitOfWork(db), qrSecret)

ticketerav1.RegisterTicketeraServiceServer(s, &Servidor{
catalogo:        catgrpc.NewHandler(catalogo),
inventoryRemote: publicInventory, ordenes: ordgrpc.NewHandler(ordenes), entrada: notgrpc.NewHandler(notificaciones),
})
return &Aplicacion{
Catalogo: catalogo, Ordenes: ordenes,
Notificaciones: notificaciones, inventoryConn: inventoryConn,
}, nil
}

// IniciarJobs lanza los procesos en segundo plano del monolito; terminan al cancelarse ctx.
// Pagos ya NO se inicia aquí: el consumidor payments-service (grupo pagos-operacion) es el único dueño de payments.pagos.
func (a *Aplicacion) IniciarJobs(ctx context.Context, kafkaBrokers string, dec ordkafka.Decodificador) {
ttl := 24 * time.Hour
if raw := os.Getenv("REDIS_IDEMPOTENCY_TTL"); raw != "" {
if parsed, err := time.ParseDuration(raw); err == nil && parsed > 0 {
ttl = parsed
}
}
redisAddr := envOr("REDIS_ADDR", "redis:6379")

ordDedup := idempotency.New(redisAddr, "orders-saga", ttl)
notOrdenDedup := idempotency.New(redisAddr, "notifications-orden-creada", ttl)
notPagoDedup := idempotency.New(redisAddr, "notifications-pago-aprobado", ttl)
notRechazoDedup := idempotency.New(redisAddr, "notifications-pago-rechazado", ttl)
notExpiradaDedup := idempotency.New(redisAddr, "notifications-reserva-expirada", ttl)

ordkafka.NewConsumidor(a.Ordenes, kafkaBrokers, dec, ordDedup).Iniciar(ctx)
notkafka.NuevoConsumidor(a.Notificaciones, kafkaBrokers, dec, notOrdenDedup, notPagoDedup, notRechazoDedup, notExpiradaDedup).Iniciar(ctx)
}

func envOr(key, fallback string) string {
if value := os.Getenv(key); value != "" {
return value
}
return fallback
}
