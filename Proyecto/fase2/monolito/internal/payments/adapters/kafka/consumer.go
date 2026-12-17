package kafka

import (
	"context"
	"encoding/json"
	"errors"

	"ticketera/internal/payments/app"
	"ticketera/internal/payments/domain"
	"ticketera/internal/platform/idempotency"
	platformkafka "ticketera/internal/platform/kafka"
)

const Grupo = "pagos-operacion"

type Decodificador interface {
	Decodificar(ctx context.Context, msg []byte) ([]byte, error)
}

type Consumidor struct{ interno *platformkafka.Consumidor }

// NuevoConsumidor es el constructor usado por bootstrap. Se mantiene explícito el tipo del
// deduplicador para que el contrato de infraestructura no entre al dominio de Pagos.
func NuevoConsumidor(svc *app.Service, brokers string, dec Decodificador, dedup *idempotency.Store) *Consumidor {
	handler := func(ctx context.Context, doc []byte) (string, func(context.Context) error, error) {
		var e domain.OrdenCreada
		if err := json.Unmarshal(doc, &e); err != nil {
			return "", nil, err
		}
		return e.EventID, func(ctx context.Context) error { return svc.ProcesarOrdenCreada(ctx, e) }, nil
	}
	return &Consumidor{interno: platformkafka.NewConsumidor(brokers, Grupo, dec, dedup, handler, permanente)}
}

func (c *Consumidor) Iniciar(ctx context.Context) { c.interno.Iniciar(ctx, "OrdenCreada") }

func permanente(err error) bool {
	return errors.Is(err, domain.ErrDatosInvalidos)
}
