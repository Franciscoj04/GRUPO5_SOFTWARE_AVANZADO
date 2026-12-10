// Package events guarda eventos de dominio en el Outbox dentro de la transacción del llamador.
// El payload se serializa a Avro (formato Confluent) ANTES de insertarlo: lo que queda en platform.outbox
// ya es el mensaje final que el publicador enviará a Kafka.
package events

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"

	"ticketera/internal/platform/outbox"
	"ticketera/internal/shared/kernel"
)

// Codificador convierte un documento JSON de evento a bytes Avro para un tópico (lo implementa avro.Codec).
type Codificador interface {
	Codificar(topic string, doc []byte) ([]byte, error)
}

var codificador Codificador

// Usar configura el codificador al arrancar la aplicación.
func Usar(c Codificador) { codificador = c }

func Publicar(ctx context.Context, tx *sql.Tx, e kernel.Event) error {
	if codificador == nil {
		return errors.New("codificador Avro no configurado")
	}
	doc, err := json.Marshal(e)
	if err != nil {
		return err
	}
	payload, err := codificador.Codificar(e.Topic(), doc)
	if err != nil {
		return err // el evento no cumple su esquema: la transacción entera se revierte
	}
	return outbox.SaveEvent(ctx, tx, e.Topic(), e.Key(), e.Meta().CorrelationID, payload)
}
