-- =========================================================================
-- 1) BD DE INVENTORY: Cero asientos con más de una reserva viva (esperado: 0 filas)
-- =========================================================================
SELECT asiento_id, count(*) AS reservas_vivas
FROM inventory.reservas
WHERE evento_id = '22222222-2222-4222-8222-222222222222'
  AND estado IN ('ACTIVA', 'CONFIRMADA')
GROUP BY asiento_id
HAVING count(*) > 1;

-- 2) BD DE INVENTORY: Distribución por estado y chequeo capacidad <= 1000
SELECT estado, count(*) AS cantidad
FROM inventory.asientos
WHERE evento_id = '22222222-2222-4222-8222-222222222222'
GROUP BY estado
ORDER BY estado;

SELECT
  count(*) FILTER (WHERE estado = 'VENDIDO') AS vendidos,
  count(*) FILTER (WHERE estado IN ('RESERVADO', 'VENDIDO')) AS comprometidos,
  count(*) AS capacidad_total,
  CASE WHEN count(*) FILTER (WHERE estado IN ('RESERVADO', 'VENDIDO')) <= 1000
       THEN 'OK' ELSE 'SOBREVENTA' END AS resultado
FROM inventory.asientos
WHERE evento_id = '22222222-2222-4222-8222-222222222222';

-- =========================================================================
-- 3) BD DEL MONOLITO: Cero órdenes activas duplicadas por asiento (esperado: 0 filas)
-- =========================================================================
SELECT asiento_id, count(*) AS ordenes_activas
FROM orders.ordenes
WHERE evento_id = '22222222-2222-4222-8222-222222222222'
  AND estado IN ('PENDIENTE_PAGO', 'PAGADA', 'COMPLETADA')
GROUP BY asiento_id
HAVING count(*) > 1;

SELECT estado, count(*) AS cantidad
FROM orders.ordenes
WHERE evento_id = '22222222-2222-4222-8222-222222222222'
GROUP BY estado
ORDER BY estado;

-- =========================================================================
-- 4) BD DE PAYMENTS: Cero pagos duplicados por orden_id o event_id (esperado: 0 filas)
-- =========================================================================
SELECT orden_id, count(*) AS pagos_por_orden
FROM payments.pagos
GROUP BY orden_id
HAVING count(*) > 1;

SELECT event_id, count(*) AS pagos_por_evento
FROM payments.pagos
GROUP BY event_id
HAVING count(*) > 1;

SELECT estado, motivo, count(*) AS cantidad
FROM payments.pagos
GROUP BY estado, motivo
ORDER BY estado, motivo;
