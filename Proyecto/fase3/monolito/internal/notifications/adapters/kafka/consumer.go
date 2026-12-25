package kafka

import (
	"context"
	"encoding/json"
	"errors"

	"ticketera/internal/notifications/app"
	"ticketera/internal/notifications/domain"
	"ticketera/internal/platform/idempotency"
	platformkafka "ticketera/internal/platform/kafka"
)

const Grupo = "notificaciones-operacion"

type Decodificador interface {
	Decodificar(ctx context.Context, msg []byte) ([]byte, error)
}

type Consumidor struct {
	ordenes   *platformkafka.Consumidor
	pagos     *platformkafka.Consumidor
	rechazos  *platformkafka.Consumidor
	expiradas *platformkafka.Consumidor
}

func NuevoConsumidor(svc *app.Service, brokers string, dec Decodificador, ordenesDedup, pagosDedup, rechazosDedup, expiradasDedup *idempotency.Store) *Consumidor {
	ordenHandler := func(ctx context.Context, doc []byte) (string, func(context.Context) error, error) {
		var e domain.OrdenCreada
		if err := json.Unmarshal(doc, &e); err != nil {
			return "", nil, err
		}
		return e.EventID, func(ctx context.Context) error { return svc.OnOrdenCreada(ctx, e) }, nil
	}
	pagoHandler := func(ctx context.Context, doc []byte) (string, func(context.Context) error, error) {
		var e domain.PagoAprobado
		if err := json.Unmarshal(doc, &e); err != nil {
			return "", nil, err
		}
		return e.EventID, func(ctx context.Context) error { return svc.OnPagoAprobado(ctx, e) }, nil
	}
	rechazoHandler := func(ctx context.Context, doc []byte) (string, func(context.Context) error, error) {
		var e domain.PagoRechazado
		if err := json.Unmarshal(doc, &e); err != nil {
			return "", nil, err
		}
		return e.EventID, func(ctx context.Context) error { return svc.OnPagoRechazado(ctx, e) }, nil
	}
	expiradaHandler := func(ctx context.Context, doc []byte) (string, func(context.Context) error, error) {
		var e domain.ReservaExpirada
		if err := json.Unmarshal(doc, &e); err != nil {
			return "", nil, err
		}
		return e.EventID, func(ctx context.Context) error { return svc.OnReservaExpirada(ctx, e) }, nil
	}

	return &Consumidor{
		ordenes:   platformkafka.NewConsumidor(brokers, Grupo+"-ordenes", dec, ordenesDedup, ordenHandler, permanenteOrden),
		pagos:     platformkafka.NewConsumidor(brokers, Grupo+"-pagos", dec, pagosDedup, pagoHandler, permanentePago),
		rechazos:  platformkafka.NewConsumidor(brokers, Grupo+"-rechazos", dec, rechazosDedup, rechazoHandler, permanenteRechazo),
		expiradas: platformkafka.NewConsumidor(brokers, Grupo+"-expiradas", dec, expiradasDedup, expiradaHandler, permanenteExpirada),
	}
}

func (c *Consumidor) Iniciar(ctx context.Context) {
	c.ordenes.Iniciar(ctx, "OrdenCreada")
	c.pagos.Iniciar(ctx, "PagoAprobado")
	c.rechazos.Iniciar(ctx, "PagoRechazado")
	c.expiradas.Iniciar(ctx, "ReservaExpirada")
}

func permanenteOrden(err error) bool {
	return errors.Is(err, domain.ErrDatosInvalidos)
}

func permanentePago(err error) bool {
	return errors.Is(err, domain.ErrDatosInvalidos)
}

func permanenteRechazo(err error) bool { return errors.Is(err, domain.ErrDatosInvalidos) }

func permanenteExpirada(err error) bool { return errors.Is(err, domain.ErrDatosInvalidos) }
