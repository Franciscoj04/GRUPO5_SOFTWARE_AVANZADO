package tracing

import (
	"context"
	"testing"

	"github.com/segmentio/kafka-go"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/trace"
)

// La traza debe sobrevivir el recorrido request -> outbox -> Kafka -> consumidor.
func TestTrazaSobreviveOutboxYKafka(t *testing.T) {
	otel.SetTracerProvider(sdktrace.NewTracerProvider())
	ctx, root := otel.Tracer("test").Start(context.Background(), "request")
	defer root.End()

	guardado := Traceparent(ctx)
	header, publish := Produce(guardado, "OrdenCreada", "c-1")
	publish.End()
	consumido, process := Consume(context.Background(), "OrdenCreada", []kafka.Header{header})
	defer process.End()

	if got, want := trace.SpanContextFromContext(consumido).TraceID(), root.SpanContext().TraceID(); got != want {
		t.Fatalf("trace_id %s, se esperaba %s", got, want)
	}
}
