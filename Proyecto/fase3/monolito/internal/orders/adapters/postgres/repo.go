package postgres

import (
	"context"
	"database/sql"
	"errors"

	"github.com/lib/pq"

	"ticketera/internal/orders/app"
	"ticketera/internal/orders/domain"
	"ticketera/internal/platform/events"
	"ticketera/internal/shared/kernel"
)

type scanner interface{ Scan(dest ...any) error }

const selOrden = `SELECT id, reserva_id, evento_id, asiento_id, comprador_id, estado, monto_centavos, moneda,
	metodo_pago, motivo_cancelacion, codigo_qr, COALESCE(idempotency_key,''), creada_en FROM orders.ordenes `

func scanOrden(s scanner) (domain.Orden, error) {
	var o domain.Orden
	var estado string
	err := s.Scan(&o.ID, &o.ReservaID, &o.EventoID, &o.AsientoID, &o.CompradorID, &estado, &o.MontoCentavos,
		&o.Moneda, &o.MetodoPago, &o.MotivoCancelacion, &o.CodigoQR, &o.IdempotencyKey, &o.CreadaEn)
	o.Estado = domain.EstadoOrden(estado)
	return o, err
}

type Lectura struct{ db *sql.DB }

func NewLectura(db *sql.DB) *Lectura { return &Lectura{db: db} }

func (l *Lectura) ObtenerOrden(ctx context.Context, id string) (domain.Orden, error) {
	o, err := scanOrden(l.db.QueryRowContext(ctx, selOrden+`WHERE id = $1`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Orden{}, domain.ErrOrdenNoEncontrada
	}
	return o, err
}

func (l *Lectura) OrdenPorClave(ctx context.Context, compradorID, clave string) (domain.Orden, error) {
	o, err := scanOrden(l.db.QueryRowContext(ctx, selOrden+`WHERE comprador_id = $1 AND idempotency_key = $2`, compradorID, clave))
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Orden{}, domain.ErrOrdenNoEncontrada
	}
	return o, err
}

func (l *Lectura) OrdenPorReserva(ctx context.Context, reservaID string) (domain.Orden, error) {
	o, err := scanOrden(l.db.QueryRowContext(ctx, selOrden+`WHERE reserva_id = $1`, reservaID))
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Orden{}, domain.ErrOrdenNoEncontrada
	}
	return o, err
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

func (t *txPG) GuardarOrden(ctx context.Context, o domain.Orden) error {
	_, err := t.tx.ExecContext(ctx, `
		INSERT INTO orders.ordenes (id, reserva_id, evento_id, asiento_id, comprador_id, estado, monto_centavos,
			moneda, metodo_pago, idempotency_key, creada_en)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,NULLIF($10,''),$11)`,
		o.ID, o.ReservaID, o.EventoID, o.AsientoID, o.CompradorID, string(o.Estado), o.MontoCentavos,
		o.Moneda, o.MetodoPago, o.IdempotencyKey, o.CreadaEn)
	var pe *pq.Error
	if errors.As(err, &pe) && pe.Code == "23505" {
		return domain.ErrReservaYaTieneOrden
	}
	return err
}

func (t *txPG) OrdenParaActualizar(ctx context.Context, id string) (domain.Orden, error) {
	o, err := scanOrden(t.tx.QueryRowContext(ctx, selOrden+`WHERE id = $1 FOR UPDATE`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Orden{}, domain.ErrOrdenNoEncontrada
	}
	return o, err
}

func (t *txPG) ActualizarOrden(ctx context.Context, o domain.Orden) error {
	_, err := t.tx.ExecContext(ctx, `
		UPDATE orders.ordenes SET estado=$2, motivo_cancelacion=$3, codigo_qr=$4, actualizada_en=now() WHERE id=$1`,
		o.ID, string(o.Estado), o.MotivoCancelacion, o.CodigoQR)
	return err
}

func (t *txPG) Publicar(ctx context.Context, e kernel.Event) error {
	return events.Publicar(ctx, t.tx, e)
}
