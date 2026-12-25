package app

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"strings"
	"time"

	"ticketera/internal/notifications/domain"
	"ticketera/internal/shared/kernel"
)

type Validacion struct {
	Boleto     domain.Boleto
	ValidadoEn time.Time
}

type contenidoBoleto struct {
	OrdenID     string `json:"orden_id"`
	EventoID    string `json:"evento_id"`
	AsientoID   string `json:"asiento_id"`
	CompradorID string `json:"comprador_id"`
}

// ValidarBoleto admite un boleto una sola vez. La unicidad la garantiza la base de datos,
// por lo que dos escaneos simultaneos no pueden aceptarse ambos.
func (s *Service) ValidarBoleto(ctx context.Context, qr, validadoPor string) (Validacion, error) {
	c, err := s.verificarFirma(qr)
	if err != nil || validadoPor == "" {
		return Validacion{}, domain.ErrDatosInvalidos
	}
	var v Validacion
	err = s.uow.Ejecutar(ctx, func(tx Tx) error {
		b, err := tx.BoletoPorOrden(ctx, c.OrdenID)
		if err != nil {
			return err
		}
		if b.EventoID != c.EventoID || b.AsientoID != c.AsientoID || b.CompradorID != c.CompradorID {
			return domain.ErrBoletoNoEncontrado
		}
		primero, en, err := tx.RegistrarValidacion(ctx, b.ID, validadoPor, kernel.CorrelationID(ctx), s.ahora().UTC())
		if err != nil {
			return err
		}
		v = Validacion{Boleto: b, ValidadoEn: en}
		if !primero {
			return domain.ErrBoletoYaUsado
		}
		return nil
	})
	return v, err
}

func (s *Service) verificarFirma(qr string) (contenidoBoleto, error) {
	var c contenidoBoleto
	partes := strings.Split(strings.TrimSpace(qr), ".")
	if len(partes) != 3 || partes[0] != "TKT1" {
		return c, domain.ErrDatosInvalidos
	}
	payload, errP := base64.RawURLEncoding.DecodeString(partes[1])
	firma, errF := base64.RawURLEncoding.DecodeString(partes[2])
	if errP != nil || errF != nil {
		return c, domain.ErrDatosInvalidos
	}
	mac := hmac.New(sha256.New, s.secret)
	_, _ = mac.Write(payload)
	if !hmac.Equal(firma, mac.Sum(nil)) {
		return c, domain.ErrDatosInvalidos
	}
	return c, json.Unmarshal(payload, &c)
}
