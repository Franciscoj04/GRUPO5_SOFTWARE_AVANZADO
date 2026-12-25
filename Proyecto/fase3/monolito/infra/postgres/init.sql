-- 1. Esquemas independientes por módulo (nadie comparte tablas)
CREATE SCHEMA IF NOT EXISTS catalog;
CREATE SCHEMA IF NOT EXISTS inventory;
CREATE SCHEMA IF NOT EXISTS orders;
CREATE SCHEMA IF NOT EXISTS payments;
CREATE SCHEMA IF NOT EXISTS notifications;
CREATE SCHEMA IF NOT EXISTS platform;

-- 2. Tabla Outbox compartida para garantizar entrega de eventos
CREATE TABLE IF NOT EXISTS platform.outbox (
    id UUID PRIMARY KEY,
    topic VARCHAR(100) NOT NULL,
    event_key VARCHAR(100) NOT NULL,
    payload BYTEA NOT NULL, -- evento ya serializado en Avro (formato Confluent)
    correlation_id VARCHAR(100),
    status VARCHAR(20) NOT NULL DEFAULT 'PENDING', -- PENDING o SENT
    created_at TIMESTAMP NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_outbox_pending ON platform.outbox (status, created_at);

ALTER TABLE platform.outbox ADD COLUMN IF NOT EXISTS traceparent VARCHAR(100);
