package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"log/slog"
	"net"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	productorv1 "ticketera-productor/gen/productorv1"
	"ticketera-productor/internal/avro"
	productorgrpc "ticketera-productor/internal/grpc"
	producerkafka "ticketera-productor/internal/kafka"
	"ticketera-productor/internal/registry"
	"ticketera-productor/internal/service"

	"google.golang.org/grpc"
	"google.golang.org/grpc/health"
	"google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/reflection"
)

const (
	defaultTopic    = "ordenes.creadas"
	defaultBrokers  = "ticketera-kafka-kafka-bootstrap:9092"
	defaultRegistry = "http://apicurio-registry:8080/apis/ccompat/v7"
)

func main() {
	if len(os.Args) > 1 && os.Args[1] == "publish" {
		if err := publishCommand(os.Args[2:]); err != nil {
			log.Fatal(err)
		}
		return
	}
	if err := runServer(); err != nil {
		log.Fatal(err)
	}
}

func runServer() error {
	version := envOr("SCHEMA_VERSION", "1")
	if version != "1" && version != "2" {
		return fmt.Errorf("SCHEMA_VERSION debe ser 1 o 2, recibido %q", version)
	}
	topic := envOr("KAFKA_TOPIC", defaultTopic)
	brokers := envOr("KAFKA_BROKERS", defaultBrokers)
	registryURL := envOr("REGISTRY_URL", defaultRegistry)

	schemaPath := os.Getenv("SCHEMA_FILE")
	if schemaPath == "" {
		schemaPath = filepath.Join(envOr("SCHEMA_DIR", "/app/schemas"), "OrdenCreada.avsc")
		if version == "2" {
			schemaPath = filepath.Join(envOr("SCHEMA_DIR", "/app/schemas"), "OrdenCreada_v2.avsc")
		}
	}
	schema, err := os.ReadFile(schemaPath)
	if err != nil {
		return fmt.Errorf("leyendo schema %s: %w", schemaPath, err)
	}

	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer cancel()
	registryClient := registry.New(registryURL)
	registerCtx, stopRegister := context.WithTimeout(ctx, 3*time.Minute)
	schemaID, err := registryClient.RegisterWithRetry(registerCtx, "OrdenCreada-value", schema)
	stopRegister()
	if err != nil {
		return err
	}
	slog.Info("schema Avro registrado", "subject", "OrdenCreada-value", "id", schemaID, "version", version)

	encoder, err := avro.New(schema, schemaID, version)
	if err != nil {
		return err
	}
	kafkaProducer, err := producerkafka.New(brokers, topic)
	if err != nil {
		return err
	}
	defer kafkaProducer.Close()

	orderService := service.New(encoder, kafkaProducer, topic)
	grpcServer := grpc.NewServer()
	productorv1.RegisterProductorServiceServer(grpcServer, productorgrpc.NewHandler(orderService))
	healthServer := health.NewServer()
	healthServer.SetServingStatus("", grpc_health_v1.HealthCheckResponse_SERVING)
	healthServer.SetServingStatus("ticketera.productor.v1.ProductorService", grpc_health_v1.HealthCheckResponse_SERVING)
	grpc_health_v1.RegisterHealthServer(grpcServer, healthServer)
	reflection.Register(grpcServer)

	port := envOr("GRPC_PORT", "8080")
	listener, err := net.Listen("tcp", ":"+port)
	if err != nil {
		return fmt.Errorf("escuchando gRPC en %s: %w", port, err)
	}
	slog.Info("productor gRPC listo", "puerto", port, "topic", topic, "schemaVersion", version)
	go func() {
		<-ctx.Done()
		healthServer.SetServingStatus("", grpc_health_v1.HealthCheckResponse_NOT_SERVING)
		grpcServer.GracefulStop()
	}()
	if err := grpcServer.Serve(listener); err != nil && ctx.Err() == nil {
		return fmt.Errorf("servidor gRPC: %w", err)
	}
	return nil
}

// publishCommand permite probar CrearOrden desde el mismo contenedor sin depender
// de una herramienta externa de gRPC. Se usa por scripts/test-esquemas.sh.
func publishCommand(args []string) error {
	flags := flag.NewFlagSet("publish", flag.ContinueOnError)
	addr := flags.String("addr", envOr("PRODUCTOR_ADDR", "127.0.0.1:8080"), "dirección gRPC del productor")
	orderID := flags.String("orden-id", "", "id de la orden")
	seat := flags.String("asiento", "A-1", "asiento")
	amount := flags.Float64("monto", 100, "monto")
	currency := flags.String("moneda", "GTQ", "moneda")
	key := flags.String("idempotency-key", "", "clave de idempotencia")
	method := flags.String("metodo-pago", "", "método de pago opcional")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if *orderID == "" {
		*orderID = "orden-script-" + strconv.FormatInt(time.Now().UnixNano(), 10)
	}
	conn, err := grpc.Dial(*addr, grpc.WithInsecure())
	if err != nil {
		return fmt.Errorf("conectando al productor: %w", err)
	}
	defer conn.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	response, err := productorv1.NewProductorServiceClient(conn).CrearOrden(ctx, &productorv1.CrearOrdenRequest{
		OrdenId: *orderID, Asiento: *seat, Monto: *amount, Moneda: strings.ToUpper(*currency),
		IdempotencyKey: *key, MetodoPago: *method,
	})
	if err != nil {
		return err
	}
	fmt.Printf("orden publicada: ordenId=%s eventoId=%s schema=%s particion=%d offset=%d\n",
		response.GetOrdenId(), response.GetEventoId(), response.GetSchemaVersion(), response.GetParticion(), response.GetOffset())
	return nil
}

func envOr(key, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(key)); value != "" {
		return value
	}
	return fallback
}
