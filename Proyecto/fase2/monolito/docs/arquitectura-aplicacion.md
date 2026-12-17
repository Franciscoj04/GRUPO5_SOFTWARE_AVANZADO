# Arquitectura de la capa de Aplicación (Catálogo, Inventario, Órdenes y Saga)

Variante del grupo: **estadio con asientos numerados + Saga orquestada**.
Decisiones: [ADR 02 – sobreventa](adr/ADR-02-sobreventa.md) · [ADR 03 – Saga](adr/ADR-03-saga-orquestada.md).
Contratos: [`api-grpc.md`](api-grpc.md) (gRPC) y [`contratos.md`](contratos.md) (eventos Avro).

## 1. Arquitectura hexagonal de un módulo (Inventario)

Los tres módulos tienen la misma forma. La regla de dependencia apunta **hacia adentro**: el dominio no importa nada;
`app` solo conoce `domain` y sus propios puertos; los adaptadores implementan los puertos y son lo único que toca
gRPC, PostgreSQL, Kafka o el reloj.

```mermaid
flowchart LR
  subgraph ENTRADA["Adaptadores de entrada (driving)"]
    GRPC["gRPC handler<br/>adapters/grpc"]
    JOB["Job de expiración<br/>adapters/job"]
    KAFKAIN["Consumidor Kafka<br/>(en Órdenes: adapters/kafka)"]
  end

  subgraph NUCLEO["Núcleo del módulo"]
    direction TB
    subgraph APP["app: casos de uso + puertos"]
      CU["ReservarAsiento<br/>ObtenerDisponibilidad<br/>ConfirmarReserva<br/>LiberarReserva<br/>ExpirarReservas"]
      PUERTOS["Puertos de salida<br/>Lectura · UnitOfWork · Tx"]
    end
    subgraph DOM["domain (Go puro)"]
      D["Reserva · Asiento<br/>TTL 10 min<br/>transiciones de estado<br/>eventos ReservaCreada / ReservaExpirada"]
    end
    CU --> D
    CU --> PUERTOS
  end

  subgraph SALIDA["Adaptadores de salida (driven)"]
    PG["PostgreSQL<br/>adapters/postgres<br/>esquema inventory"]
    OB["Outbox → Avro → Kafka<br/>platform/events"]
  end

  GRPC --> CU
  JOB --> CU
  KAFKAIN --> CU
  PUERTOS -.implementado por.-> PG
  PUERTOS -.implementado por.-> OB
```

Cómo se ve en el código (`internal/inventory/`):

| Capa | Paquete | Depende de |
|---|---|---|
| Dominio | `domain/` | solo la librería estándar y `shared/kernel` (tipos de evento) |
| Casos de uso y puertos | `app/` | `domain` |
| Adaptadores | `adapters/{grpc,postgres,job}` | `app`, `domain`, librerías de infraestructura |
| Composición | `internal/bootstrap` | todo (único lugar que conecta puertos con adaptadores) |

Entre módulos **no** hay acceso a tablas ajenas. Órdenes pide datos a Inventario y Catálogo solo a través de sus
propios puertos (`Reservas`, `Precios`), implementados por `orders/adapters/gateways`, que traducen tipos y errores
(capa anticorrupción). Cada módulo usa su esquema de PostgreSQL (`catalog`, `inventory`, `orders`) sin claves foráneas
entre esquemas. Esto es lo que permitirá extraer Inventario y Pagos en la Fase 2 sin reescribir el dominio.

### Estructura de carpetas

```
internal/
  catalog/    domain · app · adapters/{grpc,postgres}
  inventory/  domain · app · adapters/{grpc,postgres,job}
  orders/     domain · app (service + saga) · adapters/{grpc,postgres,kafka,gateways}
  shared/kernel        identidad, correlación, Metadata y Event (sin infraestructura)
  platform/            auth, db, outbox, events, avro, logger  (bloque Plataforma)
  bootstrap/           raíz de composición
```

## 2. Secuencia de compra, con compensación

```mermaid
sequenceDiagram
  autonumber
  actor C as Comprador
  participant G as gRPC (JWT + roles)
  participant INV as Inventario
  participant ORD as Órdenes (orquestador)
  participant OB as Outbox → Kafka (Avro)
  participant PAG as Pagos
  participant NOT as Notificaciones

  C->>G: ReservarAsiento(evento, asiento)
  G->>INV: UPDATE asiento LIBRE→RESERVADO (atómico)
  INV-->>OB: ReservaCreada (misma transacción)
  INV-->>C: reserva_id, expira_en (+10 min)

  C->>G: CrearOrden(reserva_id, metodo_pago)
  G->>ORD: valida reserva vigente y propia, precio de la zona
  ORD-->>OB: OrdenCreada (misma transacción que la orden PENDIENTE_PAGO)
  ORD-->>C: orden PENDIENTE_PAGO

  OB->>PAG: OrdenCreada
  alt Pago aprobado
    PAG-->>OB: PagoAprobado
    OB->>ORD: PagoAprobado
    ORD->>INV: ConfirmarReserva (asiento VENDIDO)
    ORD->>ORD: orden PAGADA
    OB->>NOT: PagoAprobado
    NOT-->>OB: BoletoEmitido (código QR)
    OB->>ORD: BoletoEmitido
    ORD->>ORD: orden COMPLETADA
  else Pago rechazado (COMPENSACIÓN)
    PAG-->>OB: PagoRechazado (TARJETA_RECHAZADA / FONDOS_INSUFICIENTES)
    OB->>ORD: PagoRechazado
    ORD->>INV: LiberarReserva (asiento LIBRE)
    ORD->>ORD: orden CANCELADA (PAGO_RECHAZADO:motivo)
  else Nadie paga en 10 minutos
    INV-->>OB: ReservaExpirada (job libera el asiento)
    OB->>ORD: ReservaExpirada
    ORD->>ORD: orden CANCELADA (RESERVA_EXPIRADA)
  end
```

### Estados

```mermaid
stateDiagram-v2
  direction LR
  state "Asiento" as A {
    [*] --> LIBRE
    LIBRE --> RESERVADO: ReservarAsiento
    RESERVADO --> VENDIDO: pago aprobado
    RESERVADO --> LIBRE: pago rechazado / expira
  }
```

```mermaid
stateDiagram-v2
  direction LR
  [*] --> PENDIENTE_PAGO: CrearOrden
  PENDIENTE_PAGO --> PAGADA: PagoAprobado
  PAGADA --> COMPLETADA: BoletoEmitido
  PENDIENTE_PAGO --> CANCELADA: PagoRechazado
  PENDIENTE_PAGO --> CANCELADA: ReservaExpirada
  COMPLETADA --> [*]
  CANCELADA --> [*]
```

## 3. Garantías y cómo se comprueban

| Garantía | Mecanismo | Prueba |
|---|---|---|
| Cero sobreventa | `UPDATE … WHERE estado='LIBRE'` atómico + índice único parcial | `tests/concurrencia.sh` (200–1000 solicitudes → 1 éxito) |
| Evento y cambio de estado atómicos | Outbox en la misma transacción | `OrdenCreada`/`ReservaCreada` siempre acompañan a su fila |
| No se pierden eventos si Kafka cae | Outbox `PENDING` + `RequiredAcks=All` | detener Kafka, crear orden, reiniciar: el evento llega |
| Contrato de eventos | Esquemas Avro en Schema Registry; el evento se valida antes de guardarse | `tests/saga-simulada.sh` escenario 7 |
| Consumidores idempotentes | Decisión por estado de la orden (+ puerto opcional de Redis) | escenario 3: 5 duplicados, un solo efecto |
| Compensación correcta | `PagoRechazado` → liberar reserva → cancelar | escenario 2 |
| Eventos fuera de orden | `BoletoEmitido` espera a `PagoAprobado` (reintento) | escenario 4 |
| Correlación | `correlation_id` en metadata gRPC → cuerpo del evento → header Kafka → logs | logs JSON del monolito |

## 4. Casos límite documentados

* **Pago aprobado después de que la reserva expiró:** la orden no se resucita; se registra
  `"REQUIERE REEMBOLSO"` en el log (el reembolso real es responsabilidad de Pagos, fuera del alcance de esta fase).
* **Reserva vencida pero el job aún no corrió** (ventana de hasta 5 s): `CrearOrden` ya la rechaza por tiempo.
* **Pool de conexiones:** acotado (25) para que una ráfaga haga cola en vez de agotar Postgres.
* **Schema Registry caído en marcha:** los esquemas ya registrados quedan en memoria; se sigue publicando.
  Un consumidor con un esquema desconocido reintenta en vez de descartar.
