package outbox

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/segmentio/kafka-go"

	"ticketera/internal/platform/tracing"
)

// SaveEvent lo llaman tus compañeros DENTRO de su misma transacción (tx)
func SaveEvent(ctx context.Context, tx *sql.Tx, topic, key, correlationID string, payload []byte) error {
	query := `INSERT INTO platform.outbox (id, topic, event_key, payload, correlation_id, status, traceparent)
	          VALUES ($1, $2, $3, $4, $5, 'PENDING', $6)`
	_, err := tx.ExecContext(ctx, query, uuid.New(), topic, key, payload, correlationID, tracing.Traceparent(ctx))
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
		// Sin esto cada WriteMessages espera 1 s (valor por defecto) antes de enviar.
		BatchTimeout: 10 * time.Millisecond,
		BatchSize:    200,
	}
	defer writer.Close()
	var lockConn *sql.Conn
	leader := false
	defer func() {
		if lockConn != nil {
			_ = lockConn.Close()
		}
	}()

	ticker := time.NewTicker(250 * time.Millisecond)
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
	rows, err := db.QueryContext(ctx, `SELECT id, topic, event_key, payload, correlation_id, COALESCE(traceparent, '') FROM platform.outbox WHERE status = 'PENDING' ORDER BY created_at LIMIT 200`)
	if err != nil {
		slog.Error("Error leyendo outbox", "error", err)
		return
	}
	var ids []any
	var msgs []kafka.Message
	for rows.Next() {
		var id, topic, key, corrID, parent string
		var payload []byte
		if err := rows.Scan(&id, &topic, &key, &payload, &corrID, &parent); err != nil {
			continue
		}
		ids = append(ids, id)
		traceHeader, span := tracing.Produce(parent, topic, corrID)
		span.End()
		msgs = append(msgs, kafka.Message{
			Topic: topic,
			Key:   []byte(key),
			Value: payload,
			// correlation_id viaja en los headers
			Headers: []kafka.Header{{Key: "correlation_id", Value: []byte(corrID)}, traceHeader},
		})
	}
	rows.Close()
	if len(msgs) == 0 {
		return
	}

	// Publicación POR LOTE: un solo WriteMessages con RequireAll. Antes se enviaba un mensaje por llamada y cada una
	// esperaba el BatchTimeout de kafka-go (1 s) -> ~1 evento/s, insuficiente en la venta flash (las reservas expiraban
	// antes de que llegara el pago). Si Kafka falla, nada se marca SENT y todo el lote se reintenta (al-menos-una-vez).
	if err := writer.WriteMessages(ctx, msgs...); err != nil {
		slog.Warn("Kafka no disponible, reintentando luego", "pendientes", len(msgs), "error", err)
		return
	}
	placeholders := make([]string, len(ids))
	for i := range ids {
		placeholders[i] = "$" + strconv.Itoa(i+1)
	}
	if _, err := db.ExecContext(ctx, `UPDATE platform.outbox SET status = 'SENT' WHERE id IN (`+strings.Join(placeholders, ",")+`)`, ids...); err != nil {
		slog.Error("No se pudo marcar el lote como SENT (se republicará; los consumidores son idempotentes)", "error", err)
		return
	}
	slog.Info("Lote publicado desde Outbox", "eventos", len(msgs))
}
