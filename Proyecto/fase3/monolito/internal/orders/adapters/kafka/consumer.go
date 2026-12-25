// Package kafka es el adaptador de entrada de Órdenes para los eventos de la Saga.
// Un lector (y una goroutine) por tópico, todos en el grupo "ordenes-saga": un evento que espera a otro
// (BoletoEmitido antes que PagoAprobado) no bloquea a los demás tópicos.
//
// Los mensajes son Avro con formato Confluent (esquema en Schema Registry); el decodificador los pasa a JSON
// y de ahí a los DTO de Órdenes. Un mensaje JSON plano también se tolera (útil en pruebas).
package kafka

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"strings"
	"time"

	kg "github.com/segmentio/kafka-go"

	"ticketera/internal/platform/tracing"
	"ticketera/internal/orders/app"
	"ticketera/internal/orders/domain"
	"ticketera/internal/shared/kernel"
)

const Grupo = "ordenes-saga"

// Deduplicador es un puerto OPCIONAL (p. ej. Redis, módulo de Operación) para descartar eventos ya vistos.
// La corrección NO depende de él: los manejadores son idempotentes por estado, así que vaciar Redis es inocuo.
type Deduplicador interface {
	YaProcesado(ctx context.Context, eventID string) (bool, error)
	Marcar(ctx context.Context, eventID string) error
}

// Decodificador convierte el valor de un mensaje Kafka (Avro/Confluent) a JSON (lo implementa avro.Codec).
type Decodificador interface {
	Decodificar(ctx context.Context, msg []byte) ([]byte, error)
}

type Consumidor struct {
	svc     *app.Service
	brokers []string
	dec     Decodificador
	dedup   Deduplicador
}

func NewConsumidor(svc *app.Service, brokers string, dec Decodificador, dedup Deduplicador) *Consumidor {
	return &Consumidor{svc: svc, brokers: strings.Split(brokers, ","), dec: dec, dedup: dedup}
}

// Iniciar lanza un lector por tópico; retorna de inmediato. Terminan al cancelarse ctx.
func (c *Consumidor) Iniciar(ctx context.Context) {
	for _, topic := range []string{"PagoAprobado", "PagoRechazado", "BoletoEmitido", "ReservaExpirada"} {
		go c.leer(ctx, topic)
	}
}

func (c *Consumidor) leer(ctx context.Context, topic string) {
	r := kg.NewReader(kg.ReaderConfig{
		Brokers: c.brokers, GroupID: Grupo, Topic: topic,
		MinBytes: 1, MaxBytes: 10 << 20, MaxWait: time.Second,
		StartOffset: kg.FirstOffset,
	})
	defer r.Close()
	slog.Info("consumidor de la Saga iniciado", "topic", topic, "grupo", Grupo)

	for {
		msg, err := r.FetchMessage(ctx)
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			slog.Warn("Kafka no disponible, reintentando", "topic", topic, "error", err)
			time.Sleep(2 * time.Second)
			continue
		}
		c.procesar(ctx, topic, msg)
		// El offset se confirma SOLO después de procesar: si el proceso cae a mitad, el mensaje se reentrega.
		for {
			if err := r.CommitMessages(ctx, msg); err == nil || ctx.Err() != nil {
				break
			}
			time.Sleep(time.Second)
		}
		if ctx.Err() != nil {
			return
		}
	}
}

func (c *Consumidor) procesar(ctx context.Context, topic string, msg kg.Message) {
	ctx, span := tracing.Consume(ctx, topic, msg.Headers)
	defer span.End()
	traza := span.SpanContext().TraceID().String()
	corr := ""
	for _, h := range msg.Headers {
		if h.Key == "correlation_id" {
			corr = string(h.Value)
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
		// p. ej. Schema Registry caído al pedir un esquema aún no visto: se reintenta, no se descarta
		slog.Warn("no se pudo decodificar ahora, se reintenta", "topic", topic, "error", err, "correlation_id", corr, "trace_id", traza)
		time.Sleep(2 * time.Second)
	}
	if err != nil {
		if ctx.Err() == nil {
			slog.Error("mensaje ilegible, se descarta", "topic", topic, "error", err, "correlation_id", corr, "trace_id", traza)
		}
		return
	}
	manejar, eventID, err := decodificar(c.svc, topic, doc)
	if err != nil {
		slog.Error("mensaje ilegible, se descarta", "topic", topic, "error", err, "correlation_id", corr, "trace_id", traza)
		return
	}
	if c.dedup != nil && eventID != "" {
		if visto, err := c.dedup.YaProcesado(ctx, eventID); err == nil && visto {
			slog.Info("evento duplicado descartado", "topic", topic, "event_id", eventID, "correlation_id", corr, "trace_id", traza)
			return
		}
	}

	for intento := 1; ; intento++ {
		err = manejar(ctx)
		if err == nil {
			if c.dedup != nil && eventID != "" {
				_ = c.dedup.Marcar(ctx, eventID)
			}
			slog.Info("evento de la Saga procesado", "topic", topic, "event_id", eventID, "correlation_id", corr, "trace_id", traza)
			return
		}
		if esPermanente(err) || (errors.Is(err, domain.ErrOrdenNoPagadaAun) && intento >= 30) {
			slog.Error("evento descartado por error no recuperable", "topic", topic, "event_id", eventID,
				"error", err, "correlation_id", corr, "trace_id", traza)
			return
		}
		if ctx.Err() != nil {
			return
		}
		espera := time.Duration(intento) * 500 * time.Millisecond
		if espera > 5*time.Second {
			espera = 5 * time.Second
		}
		slog.Warn("fallo transitorio, se reintenta", "topic", topic, "intento", intento, "error", err, "correlation_id", corr, "trace_id", traza)
		time.Sleep(espera)
	}
}

// esTransitorio: fallos de red/registry al decodificar (no un mensaje corrupto).
func esTransitorio(err error) bool {
	m := err.Error()
	return strings.Contains(m, "consultando esquema") || strings.Contains(m, "connection") || strings.Contains(m, "timeout")
}

// esPermanente: reintentar no ayudará (el dato está mal). Lo demás (BD caída, etc.) se reintenta sin límite.
func esPermanente(err error) bool {
	for _, e := range []error{domain.ErrOrdenNoEncontrada, domain.ErrDatosInvalidos, domain.ErrReservaNoEncontrada,
		domain.ErrReservaNoVigente, domain.ErrTransicionInvalida} {
		if errors.Is(err, e) {
			return true
		}
	}
	return false
}

func decodificar(svc *app.Service, topic string, valor []byte) (func(context.Context) error, string, error) {
	switch topic {
	case "PagoAprobado":
		var e app.PagoAprobado
		if err := json.Unmarshal(valor, &e); err != nil {
			return nil, "", err
		}
		return func(ctx context.Context) error { return svc.OnPagoAprobado(ctx, e) }, e.EventID, nil
	case "PagoRechazado":
		var e app.PagoRechazado
		if err := json.Unmarshal(valor, &e); err != nil {
			return nil, "", err
		}
		return func(ctx context.Context) error { return svc.OnPagoRechazado(ctx, e) }, e.EventID, nil
	case "BoletoEmitido":
		var e app.BoletoEmitido
		if err := json.Unmarshal(valor, &e); err != nil {
			return nil, "", err
		}
		return func(ctx context.Context) error { return svc.OnBoletoEmitido(ctx, e) }, e.EventID, nil
	case "ReservaExpirada":
		var e app.ReservaExpirada
		if err := json.Unmarshal(valor, &e); err != nil {
			return nil, "", err
		}
		return func(ctx context.Context) error { return svc.OnReservaExpirada(ctx, e) }, e.EventID, nil
	}
	return nil, "", errors.New("tópico desconocido: " + topic)
}
