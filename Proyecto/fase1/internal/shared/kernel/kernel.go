// Package kernel es el núcleo compartido (shared kernel): tipos mínimos y sin infraestructura
// que los tres módulos de Aplicación usan para identidad, correlación y eventos de dominio.
package kernel

import (
	"context"
	"time"

	"github.com/google/uuid"
)

const (
	RolComprador     = "comprador"
	RolOrganizador   = "organizador-staff"
	RolAdministrador = "administrador"
)

// Metadata viaja en todo evento de dominio. EventID es la clave de idempotencia de los consumidores.
type Metadata struct {
	EventID       string    `json:"event_id"`
	CorrelationID string    `json:"correlation_id"`
	OccurredAt    time.Time `json:"occurred_at"`
}

// Event es un evento de dominio publicable por Outbox. Topic() es el nombre del evento y del tópico Kafka.
type Event interface {
	Topic() string
	Key() string
	Meta() Metadata
}

func NuevoID() string { return uuid.NewString() }

func EsUUID(s string) bool {
	_, err := uuid.Parse(s)
	return err == nil
}

func NuevaMetadata(ctx context.Context, ahora time.Time) Metadata {
	corr := CorrelationID(ctx)
	if corr == "" {
		corr = NuevoID()
	}
	return Metadata{EventID: NuevoID(), CorrelationID: corr, OccurredAt: ahora.UTC()}
}

// Las claves son strings porque el interceptor de Plataforma las escribe así.
func CorrelationID(ctx context.Context) string {
	v, _ := ctx.Value("correlation_id").(string)
	return v
}

func CompradorID(ctx context.Context) string {
	v, _ := ctx.Value("comprador_id").(string)
	return v
}

func Roles(ctx context.Context) []string {
	v, _ := ctx.Value("roles").([]string)
	return v
}

func TieneRol(ctx context.Context, permitidos ...string) bool {
	for _, r := range Roles(ctx) {
		for _, p := range permitidos {
			if r == p {
				return true
			}
		}
	}
	return false
}

// ConIdentidad la usa el interceptor de autenticación (y las pruebas) para dejar al usuario en el contexto.
func ConIdentidad(ctx context.Context, compradorID string, roles []string) context.Context {
	ctx = context.WithValue(ctx, "comprador_id", compradorID)
	return context.WithValue(ctx, "roles", roles)
}

// ConCorrelacion deja el id de correlación en el contexto (lo usan los consumidores de Kafka,
// que lo reciben en el header del mensaje).
func ConCorrelacion(ctx context.Context, id string) context.Context {
	if id == "" {
		return ctx
	}
	return context.WithValue(ctx, "correlation_id", id)
}
