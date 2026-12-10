// Package events guarda eventos de dominio en el Outbox dentro de la transacción del llamador.
// La codificación (hoy JSON) se cambiará a Avro + Schema Registry en la Fase D sin tocar los módulos.
package events

import (
	"context"
	"database/sql"
	"encoding/json"

	"ticketera/internal/platform/outbox"
	"ticketera/internal/shared/kernel"
)

func Publicar(ctx context.Context, tx *sql.Tx, e kernel.Event) error {
	payload, err := json.Marshal(e)
	if err != nil {
		return err
	}
	return outbox.SaveEvent(ctx, tx, e.Topic(), e.Key(), e.Meta().CorrelationID, payload)
}
