package main

import (
	"context"
	"fmt"

	ckafka "github.com/confluentinc/confluent-kafka-go/v2/kafka"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"
)

// publish envía el evento con traceparent (y tracestate) en los headers.
func publish(ctx context.Context, p *ckafka.Producer, topic string, key, value []byte) (err error) {
	ctx, span := otel.Tracer(serviceName).Start(ctx, "publish "+topic,
		trace.WithSpanKind(trace.SpanKindProducer),
		trace.WithAttributes(attribute.String("messaging.system", "kafka"),
			attribute.String("messaging.destination.name", topic)))
	defer func() {
		if err != nil {
			span.RecordError(err)
			span.SetStatus(codes.Error, err.Error())
		}
		span.End()
	}()

	carrier := propagation.MapCarrier{}
	otel.GetTextMapPropagator().Inject(ctx, carrier)
	headers := make([]ckafka.Header, 0, len(carrier))
	for k, v := range carrier {
		headers = append(headers, ckafka.Header{Key: k, Value: []byte(v)})
	}

	delivery := make(chan ckafka.Event, 1)
	if err = p.Produce(&ckafka.Message{
		TopicPartition: ckafka.TopicPartition{Topic: &topic, Partition: ckafka.PartitionAny},
		Key:            key, Value: value, Headers: headers,
	}, delivery); err != nil {
		return fmt.Errorf("publicando en Kafka: %w", err)
	}
	select {
	case <-ctx.Done():
		return ctx.Err()
	case ev := <-delivery:
		m, ok := ev.(*ckafka.Message)
		if !ok {
			return fmt.Errorf("evento de entrega inesperado: %T", ev)
		}
		return m.TopicPartition.Error
	}
}
