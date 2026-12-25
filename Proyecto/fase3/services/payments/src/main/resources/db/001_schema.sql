-- Base de datos propia de Pagos (payments_db). Idempotente: se aplica en cada arranque.
-- platform.outbox replica EXACTAMENTE la forma usada en Fase 1 / inventory.
CREATE SCHEMA IF NOT EXISTS payments;
CREATE SCHEMA IF NOT EXISTS platform;

CREATE TABLE IF NOT EXISTS payments.pagos (
    id              TEXT PRIMARY KEY,
    event_id        TEXT NOT NULL UNIQUE,
    orden_id        TEXT NOT NULL UNIQUE,
    monto_centavos  BIGINT NOT NULL CHECK (monto_centavos > 0),
    moneda          TEXT NOT NULL,
    estado          TEXT NOT NULL CHECK (estado IN ('APROBADO','RECHAZADO')),
    motivo          TEXT NOT NULL DEFAULT '',
    detalle         TEXT NOT NULL DEFAULT '',
    correlation_id  TEXT NOT NULL,
    creado_en       TIMESTAMPTZ NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_pagos_estado ON payments.pagos (estado, creado_en);

CREATE TABLE IF NOT EXISTS platform.outbox (
    id             UUID PRIMARY KEY,
    topic          VARCHAR(100) NOT NULL,
    event_key      VARCHAR(100) NOT NULL,
    payload        BYTEA NOT NULL,
    correlation_id VARCHAR(100),
    status         VARCHAR(20) NOT NULL DEFAULT 'PENDING',
    created_at     TIMESTAMP NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_payments_outbox_pending ON platform.outbox (status, created_at);

ALTER TABLE platform.outbox ADD COLUMN IF NOT EXISTS traceparent VARCHAR(100);
