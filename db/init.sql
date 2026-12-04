CREATE TABLE IF NOT EXISTS eventos (
    id             UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    nombre         TEXT        NOT NULL,
    descripcion    TEXT        NOT NULL DEFAULT '',
    lugar          TEXT        NOT NULL,
    fecha          TIMESTAMPTZ NOT NULL,
    estado         TEXT        NOT NULL DEFAULT 'ACTIVO' CHECK (estado IN ('ACTIVO','CANCELADO')),
    organizador_id TEXT        NOT NULL,
    motivo_cancelacion TEXT,
    creado_en      TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_eventos_fecha ON eventos (fecha);
