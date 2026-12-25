package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"time"

	_ "github.com/lib/pq"

	"ticketera/internal/platform/db"
)

type projectionEvent struct {
	aggregateType string
	aggregateID   string
	version       int64
	payload       []byte
}

type seatSnapshot struct {
	ID      string `json:"seat_id"`
	EventID string `json:"event_id"`
	ZoneID  string `json:"zone_id"`
	Row     string `json:"row"`
	Number  int    `json:"number"`
	State   string `json:"state"`
}

type reservationSnapshot struct {
	ID             string    `json:"reservation_id"`
	EventID        string    `json:"event_id"`
	SeatID         string    `json:"seat_id"`
	BuyerID        string    `json:"buyer_id"`
	IdempotencyKey string    `json:"idempotency_key"`
	State          string    `json:"state"`
	CreatedAt      time.Time `json:"created_at"`
	ExpiresAt      time.Time `json:"expires_at"`
}

func main() {
	ctx := context.Background()
	database, err := db.ConnectPostgres()
	if err != nil {
		log.Fatalf("conectando a PostgreSQL de Inventario: %v", err)
	}
	defer database.Close()
	if err := rebuild(ctx, database); err != nil {
		log.Fatalf("reconstruyendo proyecciones de Inventario: %v", err)
	}
	log.Print("proyecciones de Inventario reconstruidas desde event_store")
}

func rebuild(ctx context.Context, db *sql.DB) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var lockAcquired bool
	if err := tx.QueryRowContext(ctx,
		`SELECT true FROM (SELECT pg_advisory_xact_lock(78120463)) AS rebuild_lock`).Scan(&lockAcquired); err != nil {
		return err
	}
	rows, err := tx.QueryContext(ctx, `
		SELECT aggregate_type, aggregate_id, version, payload
		FROM (
			SELECT DISTINCT ON (aggregate_type, aggregate_id)
			       aggregate_type, aggregate_id, version, payload
			FROM inventory.event_store
			ORDER BY aggregate_type, aggregate_id, version DESC
		) AS latest
		ORDER BY CASE aggregate_type WHEN 'seat' THEN 0 ELSE 1 END, aggregate_id`)
	if err != nil {
		return err
	}
	var events []projectionEvent
	for rows.Next() {
		var event projectionEvent
		if err := rows.Scan(&event.aggregateType, &event.aggregateID, &event.version, &event.payload); err != nil {
			rows.Close()
			return err
		}
		events = append(events, event)
	}
	if err := rows.Close(); err != nil {
		return err
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM inventory.reservas`); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM inventory.asientos`); err != nil {
		return err
	}
	for _, event := range events {
		switch event.aggregateType {
		case "seat":
			var seat seatSnapshot
			if err := json.Unmarshal(event.payload, &seat); err != nil {
				return err
			}
			if seat.ID != event.aggregateID {
				return fmt.Errorf("seat aggregate %s no coincide con payload %s", event.aggregateID, seat.ID)
			}
			if _, err := tx.ExecContext(ctx, `
				INSERT INTO inventory.asientos (id, evento_id, zona_id, fila, numero, estado, version, actualizado_en)
				VALUES ($1,$2,$3,$4,$5,$6,$7,now())`,
				seat.ID, seat.EventID, seat.ZoneID, seat.Row, seat.Number, seat.State, event.version); err != nil {
				return err
			}
		case "reservation":
			var reservation reservationSnapshot
			if err := json.Unmarshal(event.payload, &reservation); err != nil {
				return err
			}
			if reservation.ID != event.aggregateID {
				return fmt.Errorf("reservation aggregate %s no coincide con payload %s", event.aggregateID, reservation.ID)
			}
			if _, err := tx.ExecContext(ctx, `
				INSERT INTO inventory.reservas
					(id, evento_id, asiento_id, comprador_id, idempotency_key, estado, creada_en, expira_en, version)
				VALUES ($1,$2,$3,$4,NULLIF($5,''),$6,$7,$8,$9)`,
				reservation.ID, reservation.EventID, reservation.SeatID, reservation.BuyerID,
				reservation.IdempotencyKey, reservation.State, reservation.CreatedAt, reservation.ExpiresAt, event.version); err != nil {
				return err
			}
		default:
			return fmt.Errorf("tipo de agregado desconocido: %s", event.aggregateType)
		}
	}
	return tx.Commit()
}
