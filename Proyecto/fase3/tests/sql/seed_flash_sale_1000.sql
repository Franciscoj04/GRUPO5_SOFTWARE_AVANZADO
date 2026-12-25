-- =========================================================================
-- PARTE A: Ejecutar en la BD DEL MONOLITO (esquema catalog)
-- Evento fijo para prueba de venta flash (no tocar el demo de 420 asientos).
-- =========================================================================
INSERT INTO catalog.eventos (id, nombre, descripcion, lugar, fecha, estado, moneda) VALUES
  ('22222222-2222-4222-8222-222222222222', 'Concierto Flash Sale 1000',
   'Evento de prueba de carga 500 VUs x 2 min (1,000 asientos numerados)',
   'Estadio Nacional', '2027-06-15 20:00:00+00', 'PROGRAMADO', 'GTQ')
ON CONFLICT (id) DO NOTHING;

INSERT INTO catalog.zonas (evento_id, id, nombre, precio_centavos, capacidad) VALUES
  ('22222222-2222-4222-8222-222222222222', 'VIP',     'Palco VIP', 25000, 100),
  ('22222222-2222-4222-8222-222222222222', 'PLATEA',  'Platea',    12000, 300),
  ('22222222-2222-4222-8222-222222222222', 'GENERAL', 'General',    5000, 600)
ON CONFLICT (evento_id, id) DO NOTHING;

-- =========================================================================
-- PARTE B: Ejecutar en la BD DE INVENTORY (esquema inventory)
-- VIP: 5x20=100 | PLATEA: 10x30=300 | GENERAL: 20x30=600 -> TOTAL = 1,000
-- =========================================================================
INSERT INTO inventory.asientos (id, evento_id, zona_id, fila, numero, estado)
SELECT gen_random_uuid(), '22222222-2222-4222-8222-222222222222'::uuid, z.zona, chr(64 + f), n, 'LIBRE'
FROM (VALUES ('VIP', 5, 20), ('PLATEA', 10, 30), ('GENERAL', 20, 30)) AS z(zona, filas, por_fila)
CROSS JOIN LATERAL generate_series(1, z.filas) AS f
CROSS JOIN LATERAL generate_series(1, z.por_fila) AS n
ON CONFLICT (evento_id, zona_id, fila, numero) DO NOTHING;

-- Verificación esperada: total = 1000
SELECT zona_id, count(*) AS asientos
FROM inventory.asientos
WHERE evento_id = '22222222-2222-4222-8222-222222222222'
GROUP BY zona_id
ORDER BY zona_id;
