package app

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/skip2/go-qrcode"
	"ticketera/internal/notifications/domain"
	"ticketera/internal/shared/kernel"
)

type Tx interface {
	GuardarOrdenContexto(ctx context.Context, o domain.OrdenContexto) error
	OrdenContexto(ctx context.Context, ordenID string) (domain.OrdenContexto, error)
	MarcarOrdenPorID(ctx context.Context, ordenID string, estado domain.EstadoContexto) error
	MarcarOrdenPorReserva(ctx context.Context, reservaID string, estado domain.EstadoContexto) error
	BoletoPorOrden(ctx context.Context, ordenID string) (domain.Boleto, error)
	// GuardarBoleto devuelve false cuando ya existe un boleto para la orden o el evento.
	GuardarBoleto(ctx context.Context, b domain.Boleto) (bool, error)
	Publicar(ctx context.Context, e kernel.Event) error
	// RegistrarValidacion marca el boleto como usado. Si ya lo estaba devuelve false y la fecha del primer uso.
	RegistrarValidacion(ctx context.Context, boletoID, validadoPor, correlationID string, en time.Time) (bool, time.Time, error)
}

type UnitOfWork interface {
	Ejecutar(ctx context.Context, fn func(Tx) error) error
}

type Service struct {
	uow    UnitOfWork
	secret []byte
	ahora  func() time.Time
}

func NewService(u UnitOfWork, secret string) *Service {
	return &Service{uow: u, secret: []byte(secret), ahora: time.Now}
}

func (s *Service) ConReloj(f func() time.Time) *Service { s.ahora = f; return s }

// OnOrdenCreada conserva el snapshot local requerido por el contrato de Notificaciones.
func (s *Service) OnOrdenCreada(ctx context.Context, e domain.OrdenCreada) error {
	if e.OrdenID == "" || e.EventoID == "" || e.AsientoID == "" || e.CompradorID == "" || e.MontoCentavos <= 0 || e.Moneda == "" {
		return domain.ErrDatosInvalidos
	}
	return s.uow.Ejecutar(ctx, func(tx Tx) error {
		return tx.GuardarOrdenContexto(ctx, domain.OrdenContexto{
			OrdenID: e.OrdenID, EventID: e.EventID, ReservaID: e.ReservaID, EventoID: e.EventoID,
			AsientoID: e.AsientoID, CompradorID: e.CompradorID, MontoCentavos: e.MontoCentavos,
			Moneda: e.Moneda, Estado: domain.ContextoPendientePago, CreadoEn: e.OccurredAt,
		})
	})
}

func (s *Service) OnPagoRechazado(ctx context.Context, e domain.PagoRechazado) error {
	if e.OrdenID == "" {
		return domain.ErrDatosInvalidos
	}
	return s.uow.Ejecutar(ctx, func(tx Tx) error {
		return tx.MarcarOrdenPorID(ctx, e.OrdenID, domain.ContextoPagoRechazado)
	})
}

func (s *Service) OnReservaExpirada(ctx context.Context, e domain.ReservaExpirada) error {
	if e.ReservaID == "" {
		return domain.ErrDatosInvalidos
	}
	return s.uow.Ejecutar(ctx, func(tx Tx) error {
		err := tx.MarcarOrdenPorReserva(ctx, e.ReservaID, domain.ContextoReservaExpirada)
		if errors.Is(err, domain.ErrOrdenContextoNoEncontrado) {
			return nil // la reserva pudo expirar sin que el comprador creara una orden.
		}
		return err
	})
}

// OnPagoAprobado emite un boleto una sola vez. El snapshot de OrdenCreada se obtiene del esquema
// notifications, nunca de orders, respetando la frontera de módulos.
func (s *Service) OnPagoAprobado(ctx context.Context, e domain.PagoAprobado) error {
	if e.OrdenID == "" {
		return domain.ErrDatosInvalidos
	}
	return s.uow.Ejecutar(ctx, func(tx Tx) error {
		o, err := tx.OrdenContexto(ctx, e.OrdenID)
		if errors.Is(err, domain.ErrOrdenContextoNoEncontrado) {
			return err // puede haber llegado PagoAprobado antes que OrdenCreada; Kafka reintenta.
		}
		if err != nil {
			return err
		}
		if o.Estado != "" && o.Estado != domain.ContextoPendientePago {
			return nil // la orden ya fue cancelada/rechazada/emitida; un pago tardío no genera boleto.
		}
		if _, err := tx.BoletoPorOrden(ctx, e.OrdenID); err == nil {
			return nil // idempotencia persistente, incluso con Redis vacío.
		} else if !errors.Is(err, domain.ErrBoletoNoEncontrado) {
			return err
		}

		ahora := s.ahora().UTC()
		codigo, err := s.codigoQR(o)
		if err != nil {
			return err
		}
		b := domain.Boleto{
			ID: kernel.NuevoID(), EventID: kernel.NuevoID(), OrdenID: o.OrdenID,
			EventoID: o.EventoID, AsientoID: o.AsientoID, CompradorID: o.CompradorID,
			CodigoQR: codigo, CorrelationID: e.CorrelationID, EmitidoEn: ahora,
		}
		o.Estado = domain.ContextoPagoAprobado
		if err := tx.MarcarOrdenPorID(ctx, o.OrdenID, o.Estado); err != nil {
			return err
		}
		if b.CorrelationID == "" {
			b.CorrelationID = kernel.CorrelationID(ctx)
		}
		insertado, err := tx.GuardarBoleto(ctx, b)
		if err != nil || !insertado {
			return err
		}
		return tx.Publicar(ctx, domain.BoletoEmitido{
			Metadata:    metadata(ctx, e.CorrelationID, ahora),
			BoletoID:    b.ID,
			OrdenID:     b.OrdenID,
			EventoID:    b.EventoID,
			AsientoID:   b.AsientoID,
			CompradorID: b.CompradorID,
			CodigoQR:    b.CodigoQR,
		})
	})
}

func (s *Service) codigoQR(o domain.OrdenContexto) (string, error) {
	texto, err := s.contenidoQR(o)
	if err != nil {
		return "", err
	}
	png, err := qrcode.Encode(texto, qrcode.Medium, 256)
	if err != nil {
		return "", fmt.Errorf("generar imagen QR: %w", err)
	}
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(png), nil
}

func (s *Service) contenidoQR(o domain.OrdenContexto) (string, error) {
	payload, err := json.Marshal(struct {
		OrdenID     string `json:"orden_id"`
		EventoID    string `json:"evento_id"`
		AsientoID   string `json:"asiento_id"`
		CompradorID string `json:"comprador_id"`
	}{o.OrdenID, o.EventoID, o.AsientoID, o.CompradorID})
	if err != nil {
		return "", err
	}
	mac := hmac.New(sha256.New, s.secret)
	_, _ = mac.Write(payload)
	contenido := base64.RawURLEncoding.EncodeToString(payload)
	firma := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	return fmt.Sprintf("TKT1.%s.%s", contenido, firma), nil
}

func metadata(ctx context.Context, correlationID string, ahora time.Time) kernel.Metadata {
	m := kernel.NuevaMetadata(ctx, ahora)
	if correlationID != "" {
		m.CorrelationID = correlationID
	}
	return m
}
