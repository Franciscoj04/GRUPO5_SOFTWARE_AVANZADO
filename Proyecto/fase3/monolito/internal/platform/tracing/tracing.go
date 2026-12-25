// Package tracing configura OpenTelemetry y propaga el contexto por gRPC, outbox y Kafka.
package tracing

import (
	"context"
	"log/slog"
	"os"
	"time"

	"github.com/segmentio/kafka-go"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracegrpc"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/trace"
	"google.golang.org/grpc"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

var propagator = propagation.TraceContext{}

// Init activa la exportacion solo si OTEL_EXPORTER_OTLP_ENDPOINT esta definido.
func Init(ctx context.Context, service string) func() {
	otel.SetTextMapPropagator(propagator)
	if os.Getenv("OTEL_EXPORTER_OTLP_ENDPOINT") == "" {
		return func() {}
	}
	exporter, err := otlptracegrpc.New(ctx)
	if err != nil {
		slog.Error("trazas desactivadas", "error", err)
		return func() {}
	}
	provider := sdktrace.NewTracerProvider(sdktrace.WithBatcher(exporter),
		sdktrace.WithResource(resource.NewSchemaless(attribute.String("service.name", service))))
	otel.SetTracerProvider(provider)
	return func() { _ = provider.Shutdown(context.Background()) }
}

// Traceparent devuelve el contexto actual para guardarlo junto al evento del outbox.
func Traceparent(ctx context.Context) string {
	carrier := propagation.MapCarrier{}
	propagator.Inject(ctx, carrier)
	return carrier.Get("traceparent")
}

func start(parent, name string, kind trace.SpanKind, correlationID string) (context.Context, trace.Span) {
	ctx := propagator.Extract(context.Background(), propagation.MapCarrier{"traceparent": parent})
	return otel.Tracer("ticketera").Start(ctx, name, trace.WithSpanKind(kind),
		trace.WithAttributes(attribute.String("correlation_id", correlationID)))
}

// Produce crea el span de publicacion y devuelve el header que viaja en Kafka.
func Produce(parent, topic, correlationID string) (kafka.Header, trace.Span) {
	ctx, span := start(parent, topic+" publish", trace.SpanKindProducer, correlationID)
	return kafka.Header{Key: "traceparent", Value: []byte(Traceparent(ctx))}, span
}

// Consume continua la traza recibida en los headers del mensaje.
func Consume(ctx context.Context, topic string, headers []kafka.Header) (context.Context, trace.Span) {
	var parent, correlationID string
	for _, h := range headers {
		switch h.Key {
		case "traceparent":
			parent = string(h.Value)
		case "correlation_id":
			correlationID = string(h.Value)
		}
	}
	remote := propagator.Extract(ctx, propagation.MapCarrier{"traceparent": parent})
	return otel.Tracer("ticketera").Start(remote, topic+" process", trace.WithSpanKind(trace.SpanKindConsumer),
		trace.WithAttributes(attribute.String("correlation_id", correlationID)))
}

// AccessLog escribe una linea por llamada con correlation_id y trace_id para saltar de log a traza.
func AccessLog() grpc.UnaryServerInterceptor {
	return func(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
		start := time.Now()
		response, err := handler(ctx, req)
		if info.FullMethod != "/grpc.health.v1.Health/Check" {
			correlationID := ""
			if md, ok := metadata.FromIncomingContext(ctx); ok && len(md.Get("correlation_id")) > 0 {
				correlationID = md.Get("correlation_id")[0]
			}
			span := trace.SpanFromContext(ctx)
			span.SetAttributes(attribute.String("correlation_id", correlationID))
			slog.Info("solicitud gRPC", "method", info.FullMethod, "code", status.Code(err).String(),
				"correlation_id", correlationID, "trace_id", span.SpanContext().TraceID().String(),
				"duration_ms", time.Since(start).Milliseconds())
		}
		return response, err
	}
}
