// Package kafka contiene la ejecución común de consumidores Kafka del monolito.
// Centraliza correlación, reintentos, commit posterior al procesamiento e idempotencia Redis.
package kafka

import (
	"context"
	"log/slog"
	"strings"
	"time"

	kg "github.com/segmentio/kafka-go"

	"ticketera/internal/platform/tracing"
	"ticketera/internal/platform/idempotency"
	"ticketera/internal/shared/kernel"
)

type Decodificador interface {
	Decodificar(ctx context.Context, msg []byte) ([]byte, error)
}

type Handler func(ctx context.Context, doc []byte) (eventID string, procesar func(context.Context) error, err error)

type Consumidor struct {
	brokers    []string
	grupo      string
	dec        Decodificador
	dedup      *idempotency.Store
	handler    Handler
	permanente func(error) bool
}

func NewConsumidor(brokers, grupo string, dec Decodificador, dedup *idempotency.Store, handler Handler, permanente func(error) bool) *Consumidor {
	return &Consumidor{
		brokers: strings.Split(brokers, ","), grupo: grupo, dec: dec, dedup: dedup,
		handler: handler, permanente: permanente,
	}
}

func (c *Consumidor) Iniciar(ctx context.Context, topics ...string) {
	for _, topic := range topics {
		go c.leer(ctx, topic)
	}
}

func (c *Consumidor) leer(ctx context.Context, topic string) {
	r := kg.NewReader(kg.ReaderConfig{
		Brokers: c.brokers, GroupID: c.grupo, Topic: topic,
		MinBytes: 1, MaxBytes: 10 << 20, MaxWait: time.Second,
		StartOffset: kg.FirstOffset,
	})
	defer r.Close()
	slog.Info("consumidor Kafka iniciado", "topic", topic, "grupo", c.grupo)

	for {
		msg, err := r.FetchMessage(ctx)
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			slog.Warn("Kafka no disponible, reintentando", "topic", topic, "grupo", c.grupo, "error", err)
			if !esperar(ctx, 2*time.Second) {
				return
			}
			continue
		}

		if err := c.procesar(ctx, topic, msg); err != nil && ctx.Err() != nil {
			return
		}
		for {
			if err := r.CommitMessages(ctx, msg); err == nil || ctx.Err() != nil {
				break
			}
			if !esperar(ctx, time.Second) {
				return
			}
		}
	}
}

func (c *Consumidor) procesar(ctx context.Context, topic string, msg kg.Message) error {
	ctx, span := tracing.Consume(ctx, topic, msg.Headers)
	defer span.End()
	traza := span.SpanContext().TraceID().String()
	corr := ""
	for _, h := range msg.Headers {
		if h.Key == "correlation_id" {
			corr = string(h.Value)
			break
		}
	}
	ctx = kernel.ConCorrelacion(ctx, corr)

	var doc []byte
	var err error
	for {
		doc, err = c.dec.Decodificar(ctx, msg.Value)
		if err == nil || ctx.Err() != nil || !esTransitorio(err) {
			break
		}
		slog.Warn("no se pudo decodificar ahora, se reintenta", "topic", topic, "grupo", c.grupo,
			"error", err, "correlation_id", corr, "trace_id", traza)
		if !esperar(ctx, 2*time.Second) {
			return ctx.Err()
		}
	}
	if err != nil {
		// Un evento que no cumple Avro/JSON no se puede arreglar reintentándolo. Se confirma para
		// no bloquear el particionado completo y queda registrado para troubleshooting.
		slog.Error("mensaje ilegible, se descarta", "topic", topic, "grupo", c.grupo,
			"error", err, "correlation_id", corr, "trace_id", traza)
		return nil
	}

	eventID, manejar, err := c.handler(ctx, doc)
	if err != nil {
		if c.permanente != nil && c.permanente(err) {
			slog.Error("evento rechazado por datos no recuperables", "topic", topic, "grupo", c.grupo,
				"error", err, "correlation_id", corr, "trace_id", traza)
			return nil
		}
		slog.Error("evento no interpretable", "topic", topic, "grupo", c.grupo, "error", err,
			"correlation_id", corr, "trace_id", traza)
		return nil
	}

	claimed := false
	if c.dedup != nil && eventID != "" {
		for {
			state, claimErr := c.dedup.Claim(ctx, eventID)
			if claimErr != nil {
				// Redis es una optimización de deduplicación. El estado persistente del módulo sigue
				// protegiendo el efecto, así que el sistema puede continuar si Redis está vacío o caído.
				slog.Warn("Redis no disponible; se usa idempotencia persistente", "topic", topic,
					"grupo", c.grupo, "event_id", eventID, "error", claimErr, "correlation_id", corr, "trace_id", traza)
				break
			}
			switch state {
			case idempotency.ClaimAcquired:
				claimed = true
			case idempotency.ClaimCompleted:
				slog.Info("evento duplicado descartado por Redis", "topic", topic, "grupo", c.grupo,
					"event_id", eventID, "correlation_id", corr, "trace_id", traza)
				return nil
			case idempotency.ClaimInProgress:
				if !esperar(ctx, 500*time.Millisecond) {
					return ctx.Err()
				}
				continue
			}
			break
		}
	}

	for intento := 1; ; intento++ {
		err = manejar(ctx)
		if err == nil {
			if claimed {
				if markErr := c.dedup.Mark(ctx, eventID); markErr != nil {
					slog.Warn("no se pudo marcar evento como procesado en Redis; la BD queda como barrera",
						"topic", topic, "grupo", c.grupo, "event_id", eventID, "error", markErr,
						"correlation_id", corr, "trace_id", traza)
				}
			}
			slog.Info("evento Kafka procesado", "topic", topic, "grupo", c.grupo,
				"event_id", eventID, "correlation_id", corr, "trace_id", traza)
			return nil
		}

		if c.permanente != nil && c.permanente(err) {
			if claimed {
				_ = c.dedup.Release(ctx, eventID)
			}
			slog.Error("evento rechazado por datos no recuperables", "topic", topic, "grupo", c.grupo,
				"event_id", eventID, "error", err, "correlation_id", corr, "trace_id", traza)
			return nil
		}
		if ctx.Err() != nil {
			if claimed {
				_ = c.dedup.Release(context.Background(), eventID)
			}
			return ctx.Err()
		}
		slog.Warn("fallo transitorio, se reintenta", "topic", topic, "grupo", c.grupo,
			"intento", intento, "event_id", eventID, "error", err, "correlation_id", corr, "trace_id", traza)
		if !esperar(ctx, espera(intento)) {
			if claimed {
				_ = c.dedup.Release(context.Background(), eventID)
			}
			return ctx.Err()
		}
	}
}

func esTransitorio(err error) bool {
	if err == nil {
		return false
	}
	m := strings.ToLower(err.Error())
	return strings.Contains(m, "consultando esquema") || strings.Contains(m, "connection") ||
		strings.Contains(m, "timeout") || strings.Contains(m, "temporarily")
}

func espera(intento int) time.Duration {
	d := time.Duration(intento) * 500 * time.Millisecond
	if d > 5*time.Second {
		return 5 * time.Second
	}
	return d
}

func esperar(ctx context.Context, d time.Duration) bool {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-t.C:
		return true
	}
}
