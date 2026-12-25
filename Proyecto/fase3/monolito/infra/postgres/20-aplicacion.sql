-- Fase B: tablas de Catálogo, Inventario y Órdenes. Cada módulo usa SOLO su esquema (sin FKs entre esquemas).
-- Se ejecuta después de 10-init.sql (que crea los esquemas y platform.outbox).
CREATE SCHEMA IF NOT EXISTS catalog;
CREATE SCHEMA IF NOT EXISTS inventory;
CREATE SCHEMA IF NOT EXISTS orders;

-- ===================== CATÁLOGO =====================
CREATE TABLE IF NOT EXISTS catalog.eventos (
    id          UUID PRIMARY KEY,
    nombre      TEXT        NOT NULL,
    descripcion TEXT        NOT NULL DEFAULT '',
    lugar       TEXT        NOT NULL,
    fecha       TIMESTAMPTZ NOT NULL,
    estado      TEXT        NOT NULL DEFAULT 'PROGRAMADO' CHECK (estado IN ('PROGRAMADO','CANCELADO')),
    moneda      TEXT        NOT NULL DEFAULT 'GTQ'
);

CREATE TABLE IF NOT EXISTS catalog.zonas (
    evento_id       UUID    NOT NULL REFERENCES catalog.eventos(id),
    id              TEXT    NOT NULL,
    nombre          TEXT    NOT NULL,
    precio_centavos BIGINT  NOT NULL CHECK (precio_centavos > 0),
    capacidad       INT     NOT NULL CHECK (capacidad > 0),
    PRIMARY KEY (evento_id, id)
);

-- ===================== INVENTARIO =====================
-- evento_id NO tiene FK a catalog: los módulos no comparten tablas; solo se conocen por el id.
CREATE TABLE IF NOT EXISTS inventory.asientos (
    id             UUID PRIMARY KEY,
    evento_id      UUID        NOT NULL,
    zona_id        TEXT        NOT NULL,
    fila           TEXT        NOT NULL,
    numero         INT         NOT NULL,
    estado         TEXT        NOT NULL DEFAULT 'LIBRE' CHECK (estado IN ('LIBRE','RESERVADO','VENDIDO')),
    actualizado_en TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (evento_id, zona_id, fila, numero)
);
CREATE INDEX IF NOT EXISTS idx_asientos_evento_estado ON inventory.asientos (evento_id, zona_id, estado);

CREATE TABLE IF NOT EXISTS inventory.reservas (
    id              UUID PRIMARY KEY,
    evento_id       UUID        NOT NULL,
    asiento_id      UUID        NOT NULL REFERENCES inventory.asientos(id),
    comprador_id    TEXT        NOT NULL,
    idempotency_key TEXT,
    estado          TEXT        NOT NULL CHECK (estado IN ('ACTIVA','CONFIRMADA','LIBERADA','EXPIRADA')),
    creada_en       TIMESTAMPTZ NOT NULL,
    expira_en       TIMESTAMPTZ NOT NULL
);
-- Red de seguridad contra sobreventa: un asiento no puede tener dos reservas vivas a la vez.
CREATE UNIQUE INDEX IF NOT EXISTS uq_reserva_viva_por_asiento
    ON inventory.reservas (asiento_id) WHERE estado IN ('ACTIVA','CONFIRMADA');
CREATE UNIQUE INDEX IF NOT EXISTS uq_reserva_idempotencia
    ON inventory.reservas (comprador_id, idempotency_key) WHERE idempotency_key IS NOT NULL;
CREATE INDEX IF NOT EXISTS idx_reservas_vencidas ON inventory.reservas (expira_en) WHERE estado = 'ACTIVA';

-- ===================== ÓRDENES =====================
CREATE TABLE IF NOT EXISTS orders.ordenes (
    id                 UUID PRIMARY KEY,
    reserva_id         UUID        NOT NULL UNIQUE,
    evento_id          UUID        NOT NULL,
    asiento_id         UUID        NOT NULL,
    comprador_id       TEXT        NOT NULL,
    estado             TEXT        NOT NULL CHECK (estado IN ('PENDIENTE_PAGO','PAGADA','COMPLETADA','CANCELADA')),
    monto_centavos     BIGINT      NOT NULL CHECK (monto_centavos > 0),
    moneda             TEXT        NOT NULL,
    metodo_pago        TEXT        NOT NULL,
    motivo_cancelacion TEXT        NOT NULL DEFAULT '',
    codigo_qr          TEXT        NOT NULL DEFAULT '',
    idempotency_key    TEXT,
    creada_en          TIMESTAMPTZ NOT NULL,
    actualizada_en     TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX IF NOT EXISTS uq_orden_idempotencia
    ON orders.ordenes (comprador_id, idempotency_key) WHERE idempotency_key IS NOT NULL;
CREATE INDEX IF NOT EXISTS idx_ordenes_comprador ON orders.ordenes (comprador_id);

-- ===================== PAGOS =====================
-- Pagos conserva su propio agregado y nunca consulta orders.ordenes. La orden recibida por
-- Kafka es el snapshot necesario para decidir el cobro simulado.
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

-- ===================== NOTIFICACIONES =====================
-- Notificaciones guarda el contexto de OrdenCreada porque no puede leer el esquema orders.
CREATE TABLE IF NOT EXISTS notifications.ordenes_contexto (
    orden_id        TEXT PRIMARY KEY,
    event_id        TEXT NOT NULL UNIQUE,
    reserva_id      TEXT NOT NULL,
    evento_id       TEXT NOT NULL,
    asiento_id      TEXT NOT NULL,
    comprador_id    TEXT NOT NULL,
    monto_centavos  BIGINT NOT NULL CHECK (monto_centavos > 0),
    moneda          TEXT NOT NULL,
    estado          TEXT NOT NULL DEFAULT 'PENDIENTE_PAGO'
                    CHECK (estado IN ('PENDIENTE_PAGO','PAGO_APROBADO','PAGO_RECHAZADO','RESERVA_EXPIRADA')),
    creado_en       TIMESTAMPTZ NOT NULL,
    actualizado_en  TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS notifications.boletos (
    id              TEXT PRIMARY KEY,
    event_id        TEXT NOT NULL UNIQUE,
    orden_id        TEXT NOT NULL UNIQUE,
    evento_id       TEXT NOT NULL,
    asiento_id      TEXT NOT NULL,
    comprador_id    TEXT NOT NULL,
    codigo_qr       TEXT NOT NULL,
    correlation_id  TEXT NOT NULL,
    emitido_en      TIMESTAMPTZ NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_boletos_comprador ON notifications.boletos (comprador_id);

-- Un boleto admite una sola entrada: la clave primaria hace idempotente la validacion.
CREATE TABLE IF NOT EXISTS notifications.validaciones (
    boleto_id       TEXT PRIMARY KEY REFERENCES notifications.boletos (id),
    validado_por    TEXT NOT NULL,
    correlation_id  TEXT NOT NULL,
    validado_en     TIMESTAMPTZ NOT NULL
);

-- ===================== DATOS DE DEMOSTRACIÓN =====================
-- Un estadio con 3 zonas (420 asientos numerados). IDs fijos para poder usarlos en pruebas y grpcurl.
INSERT INTO catalog.eventos (id, nombre, descripcion, lugar, fecha, moneda) VALUES
  ('11111111-1111-4111-8111-111111111111', 'Clásico Nacional', 'Final del torneo apertura',
   'Estadio Nacional', '2027-03-20 20:00:00+00', 'GTQ')
ON CONFLICT DO NOTHING;

INSERT INTO catalog.zonas (evento_id, id, nombre, precio_centavos, capacidad) VALUES
  ('11111111-1111-4111-8111-111111111111', 'VIP',     'Palco VIP',   25000,  20),
  ('11111111-1111-4111-8111-111111111111', 'PLATEA',  'Platea',      12000, 100),
  ('11111111-1111-4111-8111-111111111111', 'GENERAL', 'General',      5000, 300)
ON CONFLICT DO NOTHING;

-- zona, filas, asientos por fila
INSERT INTO inventory.asientos (id, evento_id, zona_id, fila, numero)
SELECT gen_random_uuid(), '11111111-1111-4111-8111-111111111111'::uuid, z.zona, chr(64 + f), n
FROM (VALUES ('VIP', 2, 10), ('PLATEA', 5, 20), ('GENERAL', 10, 30)) AS z(zona, filas, por_fila)
CROSS JOIN LATERAL generate_series(1, z.filas) AS f
CROSS JOIN LATERAL generate_series(1, z.por_fila) AS n
ON CONFLICT DO NOTHING;
