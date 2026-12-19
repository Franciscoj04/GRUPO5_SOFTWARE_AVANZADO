package postgres

import (
	"context"
	"database/sql"
	"errors"

	"github.com/lib/pq"

	"ticketera/internal/payments/app"
	"ticketera/internal/payments/domain"
	"ticketera/internal/platform/events"
	"ticketera/internal/shared/kernel"
)

type scanner interface{ Scan(dest ...any) error }

const selPago = `SELECT id, event_id, orden_id, monto_centavos, moneda, estado, motivo, detalle,
	correlation_id, creado_en FROM payments.pagos `

func scanPago(s scanner) (domain.Pago, error) {
	var p domain.Pago
	var estado string
	if err := s.Scan(&p.ID, &p.EventID, &p.OrdenID, &p.MontoCentavos, &p.Moneda, &estado,
		&p.Motivo, &p.Detalle, &p.CorrelationID, &p.CreadoEn); err != nil {
		return domain.Pago{}, err
	}
	p.Estado = domain.EstadoPago(estado)
	return p, nil
}

type Lectura struct{ db *sql.DB }

func NewLectura(db *sql.DB) *Lectura { return &Lectura{db: db} }

func (l *Lectura) PagoPorOrden(ctx context.Context, ordenID string) (domain.Pago, error) {
	p, err := scanPago(l.db.QueryRowContext(ctx, selPago+`WHERE orden_id = $1`, ordenID))
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Pago{}, domain.ErrPagoNoEncontrado
	}
	return p, err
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

func (t *txPG) PagoPorOrden(ctx context.Context, ordenID string) (domain.Pago, error) {
	p, err := scanPago(t.tx.QueryRowContext(ctx, selPago+`WHERE orden_id = $1 FOR UPDATE`, ordenID))
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Pago{}, domain.ErrPagoNoEncontrado
	}
	return p, err
}

func (t *txPG) GuardarPago(ctx context.Context, p domain.Pago) (bool, error) {
	result, err := t.tx.ExecContext(ctx, `
		INSERT INTO payments.pagos
			(id, event_id, orden_id, monto_centavos, moneda, estado, motivo, detalle, correlation_id, creado_en)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)
		ON CONFLICT (orden_id) DO NOTHING`,
		p.ID, p.EventID, p.OrdenID, p.MontoCentavos, p.Moneda, string(p.Estado), p.Motivo, p.Detalle,
		p.CorrelationID, p.CreadoEn)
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

func (t *txPG) Publicar(ctx context.Context, e kernel.Event) error {
	return events.Publicar(ctx, t.tx, e)
}

var _ app.Lectura = (*Lectura)(nil)
var _ app.UnitOfWork = (*UnitOfWork)(nil)
