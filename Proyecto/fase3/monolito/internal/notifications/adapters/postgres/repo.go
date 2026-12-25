package postgres

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/lib/pq"

	"ticketera/internal/notifications/app"
	"ticketera/internal/notifications/domain"
	"ticketera/internal/platform/events"
	"ticketera/internal/shared/kernel"
)

type scanner interface{ Scan(dest ...any) error }

const selContexto = `SELECT orden_id, event_id, reserva_id, evento_id, asiento_id, comprador_id,
	monto_centavos, moneda, estado, creado_en FROM notifications.ordenes_contexto `

func scanContexto(s scanner) (domain.OrdenContexto, error) {
	var o domain.OrdenContexto
	var estado string
	err := s.Scan(&o.OrdenID, &o.EventID, &o.ReservaID, &o.EventoID, &o.AsientoID,
		&o.CompradorID, &o.MontoCentavos, &o.Moneda, &estado, &o.CreadoEn)
	o.Estado = domain.EstadoContexto(estado)
	return o, err
}

const selBoleto = `SELECT id, event_id, orden_id, evento_id, asiento_id, comprador_id,
	codigo_qr, correlation_id, emitido_en FROM notifications.boletos `

func scanBoleto(s scanner) (domain.Boleto, error) {
	var b domain.Boleto
	return b, s.Scan(&b.ID, &b.EventID, &b.OrdenID, &b.EventoID, &b.AsientoID, &b.CompradorID,
		&b.CodigoQR, &b.CorrelationID, &b.EmitidoEn)
}

type UnitOfWork struct{ db *sql.DB }

func NewUnitOfWork(db *sql.DB) *UnitOfWork { return &UnitOfWork{db: db} }

func (u *UnitOfWork) Ejecutar(ctx context.Context, fn func(app.Tx) error) error {
	tx, err := u.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	if err := fn(&txPG{tx: tx}); err != nil {
		_ = tx.Rollback()
		return err
	}
	return tx.Commit()
}

type txPG struct{ tx *sql.Tx }

func (t *txPG) GuardarOrdenContexto(ctx context.Context, o domain.OrdenContexto) error {
	_, err := t.tx.ExecContext(ctx, `
		INSERT INTO notifications.ordenes_contexto
			(orden_id, event_id, reserva_id, evento_id, asiento_id, comprador_id, monto_centavos, moneda, estado, creado_en)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)
		ON CONFLICT (orden_id) DO UPDATE SET
			reserva_id=EXCLUDED.reserva_id, evento_id=EXCLUDED.evento_id, asiento_id=EXCLUDED.asiento_id,
			comprador_id=EXCLUDED.comprador_id, monto_centavos=EXCLUDED.monto_centavos,
			moneda=EXCLUDED.moneda, actualizado_en=now()`,
		o.OrdenID, o.EventID, o.ReservaID, o.EventoID, o.AsientoID, o.CompradorID,
		o.MontoCentavos, o.Moneda, string(o.Estado), o.CreadoEn)
	return err
}

func (t *txPG) OrdenContexto(ctx context.Context, ordenID string) (domain.OrdenContexto, error) {
	o, err := scanContexto(t.tx.QueryRowContext(ctx, selContexto+`WHERE orden_id = $1`, ordenID))
	if errors.Is(err, sql.ErrNoRows) {
		return domain.OrdenContexto{}, domain.ErrOrdenContextoNoEncontrado
	}
	return o, err
}

func (t *txPG) MarcarOrdenPorID(ctx context.Context, ordenID string, estado domain.EstadoContexto) error {
	result, err := t.tx.ExecContext(ctx, `
		UPDATE notifications.ordenes_contexto SET estado=$2, actualizado_en=now()
		WHERE orden_id=$1 AND estado='PENDIENTE_PAGO'`, ordenID, string(estado))
	if err != nil {
		return err
	}
	if n, err := result.RowsAffected(); err == nil && n == 0 {
		var existe bool
		if err := t.tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM notifications.ordenes_contexto WHERE orden_id=$1)`, ordenID).Scan(&existe); err != nil {
			return err
		}
		if !existe {
			return domain.ErrOrdenContextoNoEncontrado
		}
	}
	return nil
}

func (t *txPG) MarcarOrdenPorReserva(ctx context.Context, reservaID string, estado domain.EstadoContexto) error {
	result, err := t.tx.ExecContext(ctx, `
		UPDATE notifications.ordenes_contexto SET estado=$2, actualizado_en=now()
		WHERE reserva_id=$1 AND estado='PENDIENTE_PAGO'`, reservaID, string(estado))
	if err != nil {
		return err
	}
	if n, err := result.RowsAffected(); err == nil && n == 0 {
		var existe bool
		if err := t.tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM notifications.ordenes_contexto WHERE reserva_id=$1)`, reservaID).Scan(&existe); err != nil {
			return err
		}
		if !existe {
			return domain.ErrOrdenContextoNoEncontrado
		}
	}
	return nil
}

func (t *txPG) BoletoPorOrden(ctx context.Context, ordenID string) (domain.Boleto, error) {
	b, err := scanBoleto(t.tx.QueryRowContext(ctx, selBoleto+`WHERE orden_id = $1`, ordenID))
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Boleto{}, domain.ErrBoletoNoEncontrado
	}
	return b, err
}

func (t *txPG) GuardarBoleto(ctx context.Context, b domain.Boleto) (bool, error) {
	result, err := t.tx.ExecContext(ctx, `
		INSERT INTO notifications.boletos
			(id, event_id, orden_id, evento_id, asiento_id, comprador_id, codigo_qr, correlation_id, emitido_en)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)
		ON CONFLICT (orden_id) DO NOTHING`,
		b.ID, b.EventID, b.OrdenID, b.EventoID, b.AsientoID, b.CompradorID, b.CodigoQR,
		b.CorrelationID, b.EmitidoEn)
	if err != nil {
		var pe *pq.Error
		if errors.As(err, &pe) && pe.Code == "23505" {
			return false, nil
		}
		return false, err
	}
	n, err := result.RowsAffected()
	return n == 1, err
}

func (t *txPG) RegistrarValidacion(ctx context.Context, boletoID, validadoPor, correlationID string, en time.Time) (bool, time.Time, error) {
	result, err := t.tx.ExecContext(ctx, `
		INSERT INTO notifications.validaciones (boleto_id, validado_por, correlation_id, validado_en)
		VALUES ($1,$2,$3,$4)
		ON CONFLICT (boleto_id) DO NOTHING`, boletoID, validadoPor, correlationID, en)
	if err != nil {
		return false, time.Time{}, err
	}
	n, err := result.RowsAffected()
	if err != nil || n == 1 {
		return n == 1, en, err
	}
	var previo time.Time
	err = t.tx.QueryRowContext(ctx, `SELECT validado_en FROM notifications.validaciones WHERE boleto_id=$1`, boletoID).Scan(&previo)
	return false, previo, err
}

func (t *txPG) Publicar(ctx context.Context, e kernel.Event) error {
	return events.Publicar(ctx, t.tx, e)
}

var _ app.UnitOfWork = (*UnitOfWork)(nil)
