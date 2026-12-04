
CREATE TABLE IF NOT EXISTS eventos (
    id          BIGSERIAL PRIMARY KEY,          -- número autoincremental
    nombre      VARCHAR(200)  NOT NULL,
    descripcion TEXT          NOT NULL DEFAULT '',
    fecha       DATE          NOT NULL,         -- solo la fecha (sin hora)
    lugar       VARCHAR(200)  NOT NULL,
    precio      NUMERIC(10,2) NOT NULL CHECK (precio >= 0),   -- no se admiten negativos
    capacidad   INTEGER       NOT NULL CHECK (capacidad > 0), -- al menos 1 persona
    -- Solo se permiten estos dos estados:
    estado      VARCHAR(20)   NOT NULL DEFAULT 'ACTIVO'
                CHECK (estado IN ('ACTIVO', 'CANCELADO')),
    -- Nombre de quien lo creó (viene del token JWT, no es una tabla de usuarios).
    creado_por  VARCHAR(100)  NOT NULL DEFAULT 'seed',
    creado_en   TIMESTAMPTZ   NOT NULL DEFAULT now()          -- fecha y hora de creación
);

-- Índice para que buscar/ordenar por fecha sea rápido (lo usa el reporte).
CREATE INDEX IF NOT EXISTS idx_eventos_fecha ON eventos (fecha);

-- Datos de ejemplo para poder probar desde el primer minuto.
-- Nota: dos eventos comparten fecha (2026-12-12) para que el reporte "por fecha" tenga sentido.
INSERT INTO eventos (nombre, descripcion, fecha, lugar, precio, capacidad) VALUES
  ('Festival de Jazz',         'Noche de jazz en vivo con bandas locales',      '2026-12-12', 'Teatro Nacional',       250.00,  800),
  ('Conferencia Cloud Native', 'Charlas sobre Kubernetes, gRPC y seguridad',    '2026-12-12', 'Centro de Convenciones', 150.00,  400),
  ('Concierto Sinfónico',      'Orquesta sinfónica con repertorio navideño',    '2026-12-20', 'Gran Salón',            300.00, 1200);
