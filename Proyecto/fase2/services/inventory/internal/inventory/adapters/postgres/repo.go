package postgres

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"ticketera/internal/inventory/app"
	"ticketera/internal/inventory/domain"
	"ticketera/internal/platform/events"
	"ticketera/internal/shared/kernel"
)

type scanner interface{ Scan(dest ...any) error }

const selReserva = `SELECT r.id, r.evento_id, r.asiento_id, a.zona_id, r.comprador_id,
	COALESCE(r.idempotency_key,''), r.estado, r.creada_en, r.expira_en
	FROM inventory.reservas r JOIN inventory.asientos a ON a.id = r.asiento_id `

func scanReserva(s scanner) (domain.Reserva, error) {
	var r domain.Reserva
	var estado string
	err := s.Scan(&r.ID, &r.EventoID, &r.AsientoID, &r.ZonaID, &r.CompradorID,
		&r.IdempotencyKey, &estado, &r.CreadaEn, &r.ExpiraEn)
	r.Estado = domain.EstadoReserva(estado)
	return r, err
}

// ---------------- Lectura ----------------

type Lectura struct{ db *sql.DB }

func NewLectura(db *sql.DB) *Lectura { return &Lectura{db: db} }

func (l *Lectura) Disponibilidad(ctx context.Context, eventoID, zonaID string, soloLibres bool) ([]domain.ResumenZona, []domain.Asiento, error) {
	rows, err := l.db.QueryContext(ctx, `
		SELECT zona_id,
		       count(*) FILTER (WHERE estado='LIBRE'),
		       count(*) FILTER (WHERE estado='RESERVADO'),
		       count(*) FILTER (WHERE estado='VENDIDO')
		FROM inventory.asientos
		WHERE evento_id = $1 AND ($2 = '' OR zona_id = $2)
		GROUP BY zona_id ORDER BY zona_id`, eventoID, zonaID)
	if err != nil {
		return nil, nil, err
	}
	var resumen []domain.ResumenZona
	for rows.Next() {
		var z domain.ResumenZona
		if err := rows.Scan(&z.ZonaID, &z.Libres, &z.Reservados, &z.Vendidos); err != nil {
			rows.Close()
			return nil, nil, err
		}
		resumen = append(resumen, z)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, nil, err
	}

	arows, err := l.db.QueryContext(ctx, `
		SELECT id, evento_id, zona_id, fila, numero, estado
		FROM inventory.asientos
		WHERE evento_id = $1 AND ($2 = '' OR zona_id = $2) AND (NOT $3 OR estado = 'LIBRE')
		ORDER BY zona_id, fila, numero`, eventoID, zonaID, soloLibres)
	if err != nil {
		return nil, nil, err
	}
	defer arows.Close()
	var asientos []domain.Asiento
	for arows.Next() {
		var a domain.Asiento
		var estado string
		if err := arows.Scan(&a.ID, &a.EventoID, &a.ZonaID, &a.Fila, &a.Numero, &estado); err != nil {
			return nil, nil, err
		}
		a.Estado = domain.EstadoAsiento(estado)
		asientos = append(asientos, a)
	}
	return resumen, asientos, arows.Err()
}

func (l *Lectura) ObtenerReserva(ctx context.Context, id string) (domain.Reserva, error) {
	r, err := scanReserva(l.db.QueryRowContext(ctx, selReserva+`WHERE r.id = $1`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Reserva{}, domain.ErrReservaNoEncontrada
	}
	return r, err
}

// ---------------- Unidad de trabajo ----------------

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

func (t *txPG) ReservaPorClave(ctx context.Context, compradorID, clave string) (domain.Reserva, error) {
	r, err := scanReserva(t.tx.QueryRowContext(ctx,
		selReserva+`WHERE r.comprador_id = $1 AND r.idempotency_key = $2`, compradorID, clave))
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Reserva{}, domain.ErrReservaNoEncontrada
	}
	return r, err
}

// BloquearAsiento: UPDATE condicional atómico. Postgres serializa los UPDATE sobre la misma fila:
// el primero cambia LIBRE→RESERVADO; los demás reevalúan la condición, ven RESERVADO y afectan 0 filas.
func (t *txPG) BloquearAsiento(ctx context.Context, eventoID, asientoID string) (string, error) {
	var zona string
	var fila string
	var numero int
	var version int64
	err := t.tx.QueryRowContext(ctx, `
		UPDATE inventory.asientos SET estado = 'RESERVADO', version = version + 1, actualizado_en = now()
		WHERE id = $1 AND evento_id = $2 AND estado = 'LIBRE'
		RETURNING zona_id, fila, numero, version`, asientoID, eventoID).Scan(&zona, &fila, &numero, &version)
	if err == nil {
		if err := appendInventoryEvent(ctx, t.tx, "seat", asientoID, version, "SeatReserved", map[string]any{
			"seat_id": asientoID, "event_id": eventoID, "zone_id": zona,
			"row": fila, "number": numero, "state": string(domain.AsientoReservado),
		}); err != nil {
			return "", err
		}
		return zona, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return "", err
	}
	var existe bool
	if err := t.tx.QueryRowContext(ctx,
		`SELECT EXISTS (SELECT 1 FROM inventory.asientos WHERE id = $1 AND evento_id = $2)`,
		asientoID, eventoID).Scan(&existe); err != nil {
		return "", err
	}
	if !existe {
		return "", domain.ErrAsientoNoEncontrado
	}
	return "", domain.ErrAsientoNoDisponible
}

func (t *txPG) GuardarReserva(ctx context.Context, r domain.Reserva) error {
	_, err := t.tx.ExecContext(ctx, `
		INSERT INTO inventory.reservas (id, evento_id, asiento_id, comprador_id, idempotency_key, estado, creada_en, expira_en, version)
		VALUES ($1,$2,$3,$4,NULLIF($5,''),$6,$7,$8,1)`,
		r.ID, r.EventoID, r.AsientoID, r.CompradorID, r.IdempotencyKey, string(r.Estado), r.CreadaEn, r.ExpiraEn)
	if err != nil {
		return err
	}
	return appendInventoryEvent(ctx, t.tx, "reservation", r.ID, 1, "ReservationCreated", reservationSnapshot(r))
}

func (t *txPG) ReservaParaActualizar(ctx context.Context, id string) (domain.Reserva, error) {
	r, err := scanReserva(t.tx.QueryRowContext(ctx, selReserva+`WHERE r.id = $1 FOR UPDATE OF r`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Reserva{}, domain.ErrReservaNoEncontrada
	}
	return r, err
}

func (t *txPG) ActualizarReserva(ctx context.Context, r domain.Reserva) error {
	var version int64
	err := t.tx.QueryRowContext(ctx, `
		UPDATE inventory.reservas SET estado = $2, version = version + 1
		WHERE id = $1 RETURNING version`, r.ID, string(r.Estado)).Scan(&version)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.ErrReservaNoEncontrada
	}
	if err != nil {
		return err
	}
	return appendInventoryEvent(ctx, t.tx, "reservation", r.ID, version, "ReservationStateChanged", reservationSnapshot(r))
}

func (t *txPG) CambiarEstadoAsiento(ctx context.Context, asientoID string, estado domain.EstadoAsiento) error {
	var eventoID, zonaID, fila, nuevoEstado string
	var numero int
	var version int64
	err := t.tx.QueryRowContext(ctx, `
		UPDATE inventory.asientos SET estado = $2, version = version + 1, actualizado_en = now()
		WHERE id = $1 AND estado = 'RESERVADO'
		RETURNING evento_id, zona_id, fila, numero, estado, version`, asientoID, string(estado)).
		Scan(&eventoID, &zonaID, &fila, &numero, &nuevoEstado, &version)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.ErrAsientoNoDisponible
	}
	if err != nil {
		return err
	}
	return appendInventoryEvent(ctx, t.tx, "seat", asientoID, version, "SeatStateChanged", map[string]any{
		"seat_id": asientoID, "event_id": eventoID, "zone_id": zonaID,
		"row": fila, "number": numero, "state": nuevoEstado,
	})
}

func (t *txPG) ReservasVencidas(ctx context.Context, ahora time.Time, limite int) ([]domain.Reserva, error) {
	rows, err := t.tx.QueryContext(ctx, selReserva+`
		WHERE r.estado = 'ACTIVA' AND r.expira_en <= $1
		ORDER BY r.expira_en LIMIT $2
		FOR UPDATE OF r SKIP LOCKED`, ahora, limite)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.Reserva
	for rows.Next() {
		r, err := scanReserva(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (t *txPG) Publicar(ctx context.Context, e kernel.Event) error {
	return events.Publicar(ctx, t.tx, e)
}

func appendInventoryEvent(ctx context.Context, tx *sql.Tx, aggregateType, aggregateID string, version int64, eventType string, payload any) error {
	raw, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `
		INSERT INTO inventory.event_store (event_id, aggregate_type, aggregate_id, version, event_type, payload)
		VALUES ($1, $2, $3, $4, $5, $6)`,
		kernel.NuevoID(), aggregateType, aggregateID, version, eventType, raw)
	return err
}

func reservationSnapshot(r domain.Reserva) map[string]any {
	return map[string]any{
		"reservation_id": r.ID, "event_id": r.EventoID, "seat_id": r.AsientoID, "zone_id": r.ZonaID,
		"buyer_id": r.CompradorID, "idempotency_key": r.IdempotencyKey, "state": string(r.Estado),
		"created_at": r.CreadaEn.UTC(), "expires_at": r.ExpiraEn.UTC(),
	}
}
