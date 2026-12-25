// Servicio Órdenes: recibe compras, reserva por gRPC en Inventario y publica en Kafka.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"math/rand/v2"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"sync/atomic"
	"syscall"
	"time"

	ckafka "github.com/confluentinc/confluent-kafka-go/v2/kafka"
	"github.com/google/uuid"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"

	inventariov1 "ticketera-ordenes/gen/inventariov1"
	"ticketera-ordenes/internal/avro"
	"ticketera-ordenes/internal/registry"
)

const serviceName = "ordenes"

type compra struct {
	OrdenID string  `json:"ordenId"`
	Asiento string  `json:"asiento"`
	Monto   float64 `json:"monto"`
	Moneda  string  `json:"moneda"`
}

type app struct {
	topic      string
	encoder    *avro.Encoder
	producer   *ckafka.Producer
	inventario inventariov1.InventarioServiceClient // nil si no está configurado
	ready      atomic.Bool
}

var errSinAsiento = errors.New("asiento no disponible")

func env(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func (a *app) crear(ctx context.Context, c compra) (err error) {
	ctx, span := otel.Tracer(serviceName).Start(ctx, "orden.crear")
	defer func() {
		if err != nil {
			span.RecordError(err)
			span.SetStatus(codes.Error, err.Error())
		}
		span.End()
	}()

	if os.Getenv("FAULT_ENABLED") == "true" {
		ms, _ := strconv.Atoi(os.Getenv("FAULT_LATENCY_MS"))
		if ms > 0 {
			slog.WarnContext(ctx, "falla controlada: latencia artificial", "latencia_ms", ms)
			time.Sleep(time.Duration(ms) * time.Millisecond)
		}
		rate, _ := strconv.ParseFloat(os.Getenv("FAULT_ERROR_RATE"), 64)
		if rand.Float64() < rate {
			return errors.New("falla controlada: error inyectado por FAULT_ERROR_RATE")
		}
	}

	if a.inventario == nil {
		slog.WarnContext(ctx, "INVENTARIO_GRPC_ADDR vacío: se omite la reserva")
	} else {
		rctx, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
		res, err := a.inventario.ReservarAsiento(rctx, &inventariov1.ReservarAsientoRequest{
			OrdenId: c.OrdenID, Asiento: c.Asiento,
		})
		if err != nil {
			return errors.Join(errors.New("fallo al reservar en Inventario"), err)
		}
		if !res.GetReservado() {
			return errSinAsiento
		}
	}

	payload, err := a.encoder.Encode(map[string]any{
		"ordenId": c.OrdenID, "eventoId": uuid.NewString(), "asiento": c.Asiento,
		"monto": c.Monto, "moneda": c.Moneda, "idempotencyKey": "orden:" + c.OrdenID,
		"fecha": time.Now().UTC().Format(time.RFC3339Nano),
	})
	if err != nil {
		return err
	}
	kctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	return publish(kctx, a.producer, a.topic, []byte(c.OrdenID), payload)
}

func (a *app) handleCompra(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	ctx := otel.GetTextMapPropagator().Extract(r.Context(), propagation.HeaderCarrier(r.Header))
	ctx, span := otel.Tracer(serviceName).Start(ctx, methodCompra, trace.WithSpanKind(trace.SpanKindServer))
	defer span.End()

	reply := func(code int, body map[string]string) {
		observe(code, start)
		if code >= 500 {
			span.SetStatus(codes.Error, body["error"])
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(code)
		_ = json.NewEncoder(w).Encode(body)
	}

	var c compra
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&c); err != nil ||
		c.Asiento == "" || c.Monto <= 0 || len(c.Moneda) != 3 {
		reply(400, map[string]string{"error": "se requiere asiento, monto > 0 y moneda de 3 letras"})
		return
	}
	if !a.ready.Load() {
		reply(503, map[string]string{"error": "servicio iniciando"})
		return
	}
	if c.OrdenID == "" {
		c.OrdenID = uuid.NewString()
	}

	switch err := a.crear(ctx, c); {
	case errors.Is(err, errSinAsiento):
		slog.InfoContext(ctx, "compra rechazada", "causa", err.Error(), "ordenId", c.OrdenID)
		reply(409, map[string]string{"error": err.Error()})
	case err != nil:
		ordenes.WithLabelValues("error").Inc()
		slog.ErrorContext(ctx, "compra fallida", "causa", err.Error(), "ordenId", c.OrdenID)
		reply(502, map[string]string{"error": err.Error()})
	default:
		ordenes.WithLabelValues("ok").Inc()
		slog.InfoContext(ctx, "orden creada", "ordenId", c.OrdenID,
			"duracion_ms", time.Since(start).Milliseconds())
		reply(201, map[string]string{"ordenId": c.OrdenID})
	}
}

func (a *app) connect(ctx context.Context) error {
	schema, err := os.ReadFile(env("SCHEMA_FILE", "/app/schemas/OrdenCreada.avsc"))
	if err != nil {
		return err
	}
	rctx, cancel := context.WithTimeout(ctx, 3*time.Minute)
	defer cancel()
	id, err := registry.New(env("REGISTRY_URL", "http://apicurio-registry:8080/apis/ccompat/v7")).
		RegisterWithRetry(rctx, "OrdenCreada-value", schema)
	if err != nil {
		return err
	}
	if a.encoder, err = avro.New(schema, id, "1"); err != nil {
		return err
	}
	a.producer, err = ckafka.NewProducer(&ckafka.ConfigMap{
		"bootstrap.servers":  env("KAFKA_BROKERS", "ticketera-kafka-kafka-bootstrap:9092"),
		"enable.idempotence": true,
		"acks":               "all",
		"message.timeout.ms": 8000,
		// Los logs de librdkafka se reenvían a slog para que todo salga en JSON.
		"go.logs.channel.enable": true,
	})
	if err != nil {
		return err
	}
	go func() {
		for l := range a.producer.Logs() {
			slog.Warn("kafka: "+l.Message, "componente", l.Tag)
		}
	}()
	if addr := os.Getenv("INVENTARIO_GRPC_ADDR"); addr != "" {
		conn, err := grpc.NewClient(addr,
			grpc.WithTransportCredentials(insecure.NewCredentials()),
			grpc.WithStatsHandler(otelgrpc.NewClientHandler())) // inyecta traceparent en la metadata
		if err != nil {
			return err
		}
		a.inventario = inventariov1.NewInventarioServiceClient(conn)
	}
	a.ready.Store(true)
	slog.Info("órdenes listo")
	return nil
}

func main() {
	slog.SetDefault(newLogger(os.Stdout))
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	shutdown, err := initTracing(ctx)
	if err != nil {
		slog.Error("no se pudo iniciar el tracing", "causa", err.Error())
		os.Exit(1)
	}
	initMetrics()
	a := &app{topic: env("KAFKA_TOPIC", "ordenes.creadas")}

	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/compras", a.handleCompra)
	mux.Handle("GET /metrics", promhttp.Handler())
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(200) })
	mux.HandleFunc("GET /readyz", func(w http.ResponseWriter, _ *http.Request) {
		if !a.ready.Load() {
			w.WriteHeader(503)
		}
	})
	srv := &http.Server{Addr: ":" + env("HTTP_PORT", "8081"), Handler: mux, ReadHeaderTimeout: 5 * time.Second}

	go func() {
		if err := a.connect(ctx); err != nil && ctx.Err() == nil {
			slog.Error("no se pudo iniciar", "causa", err.Error())
			os.Exit(1)
		}
	}()
	go func() {
		<-ctx.Done()
		sctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = srv.Shutdown(sctx)
		_ = shutdown(sctx)
	}()
	if err := srv.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
		slog.Error("servidor HTTP", "causa", err.Error())
		os.Exit(1)
	}
}
