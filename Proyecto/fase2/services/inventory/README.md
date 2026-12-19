# Servicio de Inventario (Fase 2)

Servicio Go extraído del módulo `internal/inventory` de Fase 1. Conserva los RPC públicos
`ObtenerDisponibilidad` y `ReservarAsiento` del `TicketeraService`, y ofrece un contrato interno
`InventoryService` para que Órdenes consulte, confirme o compense reservas sin leer tablas de
Inventario.

## Ejecución y configuración

El servicio usa su propia base de datos PostgreSQL. Requiere `POSTGRES_HOST`, `POSTGRES_USER`,
`POSTGRES_PASSWORD` y `POSTGRES_DB`; también requiere `KEYCLOAK_URL`, `KAFKA_BROKERS` y
`SCHEMA_REGISTRY_URL`. `INVENTORY_INTERNAL_TOKEN` debe ser un secreto compartido sólo entre
Inventario y el monolito: protege los RPC de Saga que no son expuestos al cliente.

El proceso aplica migraciones versionadas al iniciar, registra los esquemas Avro de Fase 1,
ejecuta el Outbox y el expirador de reservas, expone health gRPC y publica métricas Prometheus en
`:9090/metrics`. La imagen corre como usuario no root. La configuración de red y réplicas corresponde
a `k8s/` y Helm, coordinados por Plataforma.

## Migración desde Fase 1

1. Detener o poner en modo sólo lectura las escrituras del monolito y dejar que el Outbox publique
   los eventos `ReservaCreada`/`ReservaExpirada` pendientes.
2. Ejecutar `scripts/migrate_fase1.sh` con `SOURCE_DATABASE_URL` y `INVENTORY_DATABASE_URL`.
   La cuenta destino debe tener permisos de DDL y escritura. La versión mayor del cliente `pg_dump`
   debe ser igual o superior a la del origen y no superior a la del destino. El script valida y
   registra la migración para no importar dos veces al reiniciar.
3. Arrancar Inventario y verificar su health gRPC y `/metrics`.
4. Apuntar el monolito a `INVENTORY_GRPC_TARGET`; sólo entonces habilitar tráfico de escritura a
   la ruta nueva. No habilitar escrituras en ambos lados a la vez.

El Compose de desarrollo automatiza el orden de arranque: levanta las dos bases y el servicio,
ejecuta la migración inicial y finalmente arranca el monolito en modo remoto. En una instalación
existente, detener escrituras y ejecutar la migración como paso controlado antes del cambio de ruta.
El corte usa pausa de escrituras, snapshot y cambio de ruta; no hay doble escritura. `evento_id`
identifica una función programada concreta (por ejemplo, una fecha y hora), no la obra o serie.
Dos funciones de la misma obra tienen IDs distintos y pueden reutilizar zona, fila y número de
asiento sin colisionar. No se agrega un identificador de obra padre en esta fase.
El esquema de origen se conserva en modo lectura para validar el corte. Después de aceptar escrituras
en Inventario, una vuelta requiere una migración inversa de datos que aún no está automatizada; no se
debe cambiar la ruta a ciegas.

## Event Sourcing y CQRS

Cada modificación de asiento y reserva agrega un evento inmutable en `inventory.event_store` con
versión única por agregado. La proyección de lectura vive en `inventory.asientos` y
`inventory.reservas`. Las filas de proyección y eventos se actualizan en una misma transacción; los
updates condicionales, versiones y el índice único parcial impiden doble venta incluso entre réplicas.
`cmd/rebuild-projections` reconstruye las proyecciones desde el último snapshot de cada agregado;
ejecutarlo sólo durante una ventana de mantenimiento, con escrituras detenidas.

## Verificación

```bash
make test
docker build -t ticketera-inventory:dev .
```

`make test` requiere `protoc`, `protoc-gen-go`, `protoc-gen-go-grpc` y Go. La prueba de migración requiere PostgreSQL; la prueba
de compra end-to-end requiere Keycloak, Kafka/Schema Registry, el monolito y el servicio.
