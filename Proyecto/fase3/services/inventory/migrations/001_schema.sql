CREATE SCHEMA IF NOT EXISTS inventory;
CREATE SCHEMA IF NOT EXISTS platform;

CREATE TABLE IF NOT EXISTS inventory.asientos (
    id             UUID PRIMARY KEY,
    evento_id      UUID        NOT NULL,
    zona_id        TEXT        NOT NULL,
    fila           TEXT        NOT NULL,
    numero         INT         NOT NULL,
    estado         TEXT        NOT NULL DEFAULT 'LIBRE' CHECK (estado IN ('LIBRE','RESERVADO','VENDIDO')),
    actualizado_en TIMESTAMPTZ NOT NULL DEFAULT now(),
    version        BIGINT      NOT NULL DEFAULT 0,
    UNIQUE (evento_id, zona_id, fila, numero)
);
ALTER TABLE inventory.asientos ADD COLUMN IF NOT EXISTS version BIGINT NOT NULL DEFAULT 0;
CREATE INDEX IF NOT EXISTS idx_asientos_evento_estado
    ON inventory.asientos (evento_id, zona_id, estado);

CREATE TABLE IF NOT EXISTS inventory.reservas (
    id              UUID PRIMARY KEY,
    evento_id       UUID        NOT NULL,
    asiento_id      UUID        NOT NULL REFERENCES inventory.asientos(id),
    comprador_id    TEXT        NOT NULL,
    idempotency_key TEXT,
    estado          TEXT        NOT NULL CHECK (estado IN ('ACTIVA','CONFIRMADA','LIBERADA','EXPIRADA')),
    creada_en       TIMESTAMPTZ NOT NULL,
    expira_en       TIMESTAMPTZ NOT NULL,
    version         BIGINT      NOT NULL DEFAULT 0
);
ALTER TABLE inventory.reservas ADD COLUMN IF NOT EXISTS version BIGINT NOT NULL DEFAULT 0;
CREATE UNIQUE INDEX IF NOT EXISTS uq_reserva_viva_por_asiento
    ON inventory.reservas (asiento_id) WHERE estado IN ('ACTIVA','CONFIRMADA');
CREATE UNIQUE INDEX IF NOT EXISTS uq_reserva_idempotencia
    ON inventory.reservas (comprador_id, idempotency_key) WHERE idempotency_key IS NOT NULL;
CREATE INDEX IF NOT EXISTS idx_reservas_vencidas
    ON inventory.reservas (expira_en) WHERE estado = 'ACTIVA';

CREATE TABLE IF NOT EXISTS inventory.event_store (
    event_id       UUID        PRIMARY KEY,
    aggregate_type TEXT        NOT NULL CHECK (aggregate_type IN ('seat', 'reservation')),
    aggregate_id   UUID        NOT NULL,
    version        BIGINT      NOT NULL CHECK (version > 0),
    event_type     TEXT        NOT NULL,
    payload        JSONB       NOT NULL,
    occurred_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (aggregate_type, aggregate_id, version)
);
CREATE INDEX IF NOT EXISTS idx_inventory_events_aggregate
    ON inventory.event_store (aggregate_type, aggregate_id, version);

CREATE TABLE IF NOT EXISTS platform.outbox (
    id UUID PRIMARY KEY,
    topic VARCHAR(100) NOT NULL,
    event_key VARCHAR(100) NOT NULL,
    payload BYTEA NOT NULL,
    correlation_id VARCHAR(100),
    status VARCHAR(20) NOT NULL DEFAULT 'PENDING',
    created_at TIMESTAMP NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_inventory_outbox_pending
    ON platform.outbox (status, created_at);

ALTER TABLE platform.outbox ADD COLUMN IF NOT EXISTS traceparent VARCHAR(100);
