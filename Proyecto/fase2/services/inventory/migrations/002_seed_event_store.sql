UPDATE inventory.asientos SET version = 1 WHERE version = 0;
INSERT INTO inventory.event_store (
    event_id, aggregate_type, aggregate_id, version, event_type, payload
)
SELECT gen_random_uuid(), 'seat', id, version, 'SeatSnapshotImported',
       jsonb_build_object(
           'seat_id', id, 'event_id', evento_id, 'zone_id', zona_id,
           'row', fila, 'number', numero, 'state', estado
       )
FROM inventory.asientos
WHERE version = 1
ON CONFLICT (aggregate_type, aggregate_id, version) DO NOTHING;

UPDATE inventory.reservas SET version = 1 WHERE version = 0;
INSERT INTO inventory.event_store (
    event_id, aggregate_type, aggregate_id, version, event_type, payload
)
SELECT gen_random_uuid(), 'reservation', r.id, r.version, 'ReservationSnapshotImported',
       jsonb_build_object(
           'reservation_id', r.id, 'event_id', r.evento_id, 'seat_id', r.asiento_id,
           'buyer_id', r.comprador_id, 'idempotency_key', r.idempotency_key,
           'state', r.estado, 'created_at', r.creada_en, 'expires_at', r.expira_en
       )
FROM inventory.reservas AS r
WHERE r.version = 1
ON CONFLICT (aggregate_type, aggregate_id, version) DO NOTHING;
