package outbox

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/segmentio/kafka-go"
)

// SaveEvent lo llaman tus compañeros DENTRO de su misma transacción (tx)
func SaveEvent(ctx context.Context, tx *sql.Tx, topic, key, correlationID string, payload []byte) error {
	query := `INSERT INTO platform.outbox (id, topic, event_key, payload, correlation_id, status)
	          VALUES ($1, $2, $3, $4, $5, 'PENDING')`
	_, err := tx.ExecContext(ctx, query, uuid.New(), topic, key, payload, correlationID)
	return err
}

// StartWorker corre en segundo plano enviando los eventos pendientes a Kafka
func StartWorker(ctx context.Context, db *sql.DB, broker string) {
	writer := &kafka.Writer{
		Addr: kafka.TCP(broker),
		// Hash por clave: los eventos de una misma entidad (orden/asiento) caen en la misma partición y conservan su orden.
		Balancer: &kafka.Hash{},
		// CRÍTICO para el Outbox: sin esto (RequireNone) WriteMessages devuelve éxito aunque Kafka esté caído,
		// el evento se marca SENT y se pierde. RequireAll espera la confirmación del broker.
		RequiredAcks: kafka.RequireAll,
	}
	defer writer.Close()
	var lockConn *sql.Conn
	leader := false
	defer func() {
		if lockConn != nil {
			_ = lockConn.Close()
		}
	}()

	ticker := time.NewTicker(2 * time.Second)
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			var err error
			lockConn, leader, err = acquireOutboxLeadership(ctx, db, lockConn, leader)
			if err != nil {
				slog.Error("No se pudo verificar liderazgo del Outbox", "error", err)
				continue
			}
			if !leader {
				continue
			}
			procesarPendientes(ctx, db, writer)
		}
	}
}

func acquireOutboxLeadership(ctx context.Context, db *sql.DB, conn *sql.Conn, leader bool) (*sql.Conn, bool, error) {
	if conn == nil {
		var err error
		conn, err = db.Conn(ctx)
		if err != nil {
			return nil, false, err
		}
	}
	var acquired bool
	if err := conn.QueryRowContext(ctx, `SELECT pg_try_advisory_lock(78120464)`).Scan(&acquired); err != nil {
		_ = conn.Close()
		return nil, false, err
	}
	if !acquired {
		return conn, false, nil
	}
	if leader {
		var released bool
		if err := conn.QueryRowContext(ctx, `SELECT pg_advisory_unlock(78120464)`).Scan(&released); err != nil {
			_ = conn.Close()
			return nil, false, err
		}
		if !released {
			return conn, false, errors.New("no se pudo conservar el lock del Outbox")
		}
	}
	return conn, true, nil
}

func procesarPendientes(ctx context.Context, db *sql.DB, writer *kafka.Writer) {
	rows, err := db.QueryContext(ctx, `SELECT id, topic, event_key, payload, correlation_id FROM platform.outbox WHERE status = 'PENDING' ORDER BY created_at LIMIT 50`)
	if err != nil {
		slog.Error("Error leyendo outbox", "error", err)
		return
	}
	defer rows.Close()

	for rows.Next() {
		var id, topic, key, corrID string
		var payload []byte
		if err := rows.Scan(&id, &topic, &key, &payload, &corrID); err != nil {
			continue
		}

		// Publicar en Kafka incluyendo el correlation_id en los headers
		err := writer.WriteMessages(ctx, kafka.Message{
			Topic:   topic,
			Key:     []byte(key),
			Value:   payload,
			Headers: []kafka.Header{{Key: "correlation_id", Value: []byte(corrID)}},
		})

		// Si Kafka está caído, err != nil: no se marca como SENT y se reintentará solo
		if err != nil {
			slog.Warn("Kafka no disponible, reintentando luego", "id", id, "error", err)
			continue
		}

		_, _ = db.ExecContext(ctx, `UPDATE platform.outbox SET status = 'SENT' WHERE id = $1`, id)
		slog.Info("Evento publicado desde Outbox", "topic", topic, "correlation_id", corrID)
	}
}
