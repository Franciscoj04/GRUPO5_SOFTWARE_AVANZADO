# Proyecto Fase 1: Ticketera de Conciertos y Eventos

## Monolito modular con arquitectura hexagonal, Kafka, Avro e idempotencia

**Repositorio:** GRUPO5_SOFTWARE_AVANZADO  
**Fase:** 1  
**Lenguaje:** Go  
**Variante:** estadio con asientos numerados  
**Técnica:** Saga orquestada por el módulo Órdenes  
**Fecha:** diciembre de 2026

---

## Índice

1. [Introducción](#1-introducción)
2. [Alcance y objetivos](#2-alcance-y-objetivos)
3. [Arquitectura](#3-arquitectura)
4. [Contratos gRPC y autenticación](#4-contratos-grpc-y-autenticación)
5. [Eventos de dominio, Avro y Outbox](#5-eventos-de-dominio-avro-y-outbox)
6. [Saga de compra y compensación](#6-saga-de-compra-y-compensación)
7. [Pagos, Notificaciones y código QR](#7-pagos-notificaciones-y-código-qr)
8. [Idempotencia y cero sobreventa](#8-idempotencia-y-cero-sobreventa)
9. [Runtime e infraestructura local](#9-runtime-e-infraestructura-local)
10. [Observabilidad](#10-observabilidad)
11. [Pruebas y evidencias](#11-pruebas-y-evidencias)
12. [Registros de decisión arquitectónica](#12-registros-de-decisión-arquitectónica)
13. [Manual de troubleshooting](#13-manual-de-troubleshooting)
14. [Conclusiones](#14-conclusiones)

---

## 1. Introducción

Una ticketera debe coordinar muchos compradores que intentan reservar el mismo asiento, pagos que pueden ser
rechazados y emisión de boletos sin duplicados. El sistema construido en esta fase resuelve ese flujo como un
monolito modular: todos los módulos se despliegan juntos, pero conservan límites de dominio, esquemas de datos,
puertos y adaptadores separados.

La solución incluye Catálogo, Inventario, Órdenes, Pagos y Notificaciones. Los módulos se comunican por contratos gRPC
y eventos de dominio publicados en Kafka mediante Avro y el patrón Outbox. Keycloak administra la identidad y los roles,
Redis participa en la idempotencia de consumidores y PostgreSQL conserva el estado transaccional.

---

## 2. Alcance y objetivos

### 2.1 Funcionalidades

* Listar eventos, zonas, precios y disponibilidad.
* Reservar un asiento durante diez minutos.
* Crear una orden sobre una reserva vigente y propia.
* Simular pagos aprobados, tarjeta rechazada o fondos insuficientes.
* Confirmar o liberar el asiento según el resultado del pago.
* Emitir un boleto con código QR verificable.
* Evitar la emisión duplicada de pagos y boletos.
* Propagar correlation_id en gRPC, Kafka, Outbox y logs.
* Mantener una sola venta exitosa ante 200 solicitudes simultáneas sobre el mismo asiento.

### 2.2 Fuera del alcance

* Pasarela de pago real.
* Frontend web o móvil.
* Microservicios independientes: la Fase 1 utiliza un solo monolito.
* Reembolso real ante un pago aprobado después de perder la reserva.

### 2.3 Estructura del proyecto

* Código modular: internal/catalog, internal/inventory, internal/orders, internal/payments e
  internal/notifications.
* Plataforma compartida: internal/platform para autenticación, base de datos, Avro, Outbox, logs e idempotencia.
* Contratos gRPC: [proto/ticketera.proto](proto/ticketera.proto).
* Esquemas Avro: [schemas](schemas/).
* Documentación detallada: [docs](docs/README.md).

---

## 3. Arquitectura

### 3.1 Diagrama de contexto C4

Archivo fuente editable: [docs/c4-contexto.mmd](docs/c4-contexto.mmd).

~~~mermaid
flowchart TB
  comprador["<b>Comprador</b><br/>Consulta eventos, reserva<br/>asientos y compra boletos"]
  staff["<b>Organizador / Administrador</b><br/>Consulta eventos y órdenes"]

  ticketera["<b>Sistema Ticketera</b><br/>Monolito modular: catálogo, inventario,<br/>órdenes, pagos simulados y boletos con QR"]

  keycloak["<b>Keycloak</b> (externo)<br/>Autenticación OIDC y JWT con roles"]

  comprador -->|"gRPC + JWT"| ticketera
  staff -->|"gRPC + JWT"| ticketera
  ticketera -->|"Valida firma y roles<br/>HTTP / JWKS"| keycloak

  classDef persona fill:#08427b,stroke:#052e56,color:#fff
  classDef sistema fill:#1168bd,stroke:#0b4884,color:#fff
  classDef externo fill:#999,stroke:#6b6b6b,color:#fff
  class comprador,staff persona
  class ticketera sistema
  class keycloak externo
~~~

### 3.2 Diagrama de contenedores C4

Archivo fuente editable: [docs/c4-contenedores.mmd](docs/c4-contenedores.mmd).

~~~mermaid
flowchart TB
  comprador["<b>Comprador</b>"]
  staff["<b>Organizador / Administrador</b>"]

  comprador -->|"gRPC + JWT"| monolito
  staff -->|"gRPC + JWT"| monolito

  subgraph SIS["Sistema Ticketera (Docker Compose)"]
    direction TB
    monolito["<b>Monolito Modular</b><br/>Go / gRPC / Hexagonal<br/>Catálogo, Inventario, Órdenes, Pagos,<br/>Notificaciones, Outbox y consumidores"]

    subgraph DATOS["Datos"]
      direction LR
      pg[("<b>PostgreSQL 16</b><br/>Un esquema por módulo<br/>+ platform.outbox")]
      redis[("<b>Redis 7</b><br/>Idempotencia<br/>SET NX EX")]
    end

    subgraph MENSAJERIA["Mensajería"]
      direction LR
      kafka["<b>Kafka (KRaft)</b><br/>Un tópico por evento"]
      sr["<b>Schema Registry</b><br/>Subjects -value"]
    end

    monolito -->|"SQL"| pg
    monolito -->|"RESP"| redis
    monolito -->|"Avro"| kafka
    monolito -->|"HTTP"| sr
  end

  monolito -->|"JWKS / HTTP"| kc["<b>Keycloak</b> (externo)<br/>OIDC, usuarios y roles"]

  classDef persona fill:#08427b,stroke:#052e56,color:#fff
  classDef cont fill:#1168bd,stroke:#0b4884,color:#fff
  classDef db fill:#2f7d4f,stroke:#1e5233,color:#fff
  classDef externo fill:#999,stroke:#6b6b6b,color:#fff
  class comprador,staff persona
  class monolito,kafka,sr cont
  class pg,redis db
  class kc externo
~~~

### 3.3 Arquitectura hexagonal de Inventario

Los módulos siguen la misma separación por capas. El dominio no depende de infraestructura; los adaptadores
implementan puertos y la composición se realiza en bootstrap.

~~~mermaid
flowchart LR
  subgraph ENTRADA["Adaptadores de entrada"]
    GRPC["gRPC"]
    JOB["Job de expiración"]
    KAFKAIN["Consumidor Kafka"]
  end
  subgraph NUCLEO["Núcleo"]
    APP["app: casos de uso y puertos"]
    DOM["domain: reservas, asientos y estados"]
    APP --> DOM
  end
  subgraph SALIDA["Adaptadores de salida"]
    PG["PostgreSQL / esquema inventory"]
    OB["Outbox / Avro / Kafka"]
  end
  GRPC --> APP
  JOB --> APP
  KAFKAIN --> APP
  APP -.-> PG
  APP -.-> OB
~~~

Detalle ampliado: [docs/arquitectura-aplicacion.md](docs/arquitectura-aplicacion.md).

### 3.4 Separación de módulos y datos

| Módulo | Responsabilidad | Esquema PostgreSQL |
|---|---|---|
| Catálogo | Eventos, zonas, precios y capacidades | catalog |
| Inventario | Asientos, reservas temporales y expiración | inventory |
| Órdenes | Orden, Saga y confirmación o compensación | orders |
| Pagos | Cobro simulado y estados de pago | payments |
| Notificaciones | Contexto local, boletos y QR | notifications |
| Plataforma | Outbox y componentes compartidos | platform |

Los módulos no leen tablas de otros módulos. Notificaciones obtiene los datos necesarios desde OrdenCreada y guarda
una copia local para emitir el boleto.

---

## 4. Contratos gRPC y autenticación

El contrato principal está en [proto/ticketera.proto](proto/ticketera.proto). Los cinco métodos son:

| Método | Módulo | Roles permitidos |
|---|---|---|
| ListarEventos | Catálogo | comprador, organizador-staff, administrador |
| ObtenerDisponibilidad | Inventario | comprador, organizador-staff, administrador |
| ReservarAsiento | Inventario | comprador, administrador |
| CrearOrden | Órdenes | comprador, administrador |
| ConsultarOrden | Órdenes | comprador, organizador-staff, administrador |

Keycloak proporciona los roles comprador, organizador-staff y administrador. El interceptor gRPC valida el token
Bearer, extrae el usuario y propaga correlation_id.

| Situación | Código gRPC |
|---|---|
| Token ausente o inválido | UNAUTHENTICATED |
| Rol no autorizado | PERMISSION_DENIED |
| Request inválido | INVALID_ARGUMENT |
| Recurso inexistente | NOT_FOUND |
| Asiento ocupado o reserva inválida | FAILED_PRECONDITION |

Guía de uso y comandos: [docs/api-grpc.md](docs/api-grpc.md).

---

## 5. Eventos de dominio, Avro y Outbox

Todos los eventos tienen event_id, correlation_id y occurred_at. El nombre del evento es también el nombre del
tópico Kafka y cada subject del Schema Registry usa el sufijo -value.

| Evento | Productor | Consumidores principales | Clave |
|---|---|---|---|
| ReservaCreada | Inventario | Órdenes | asiento_id |
| ReservaExpirada | Inventario | Órdenes | asiento_id |
| OrdenCreada | Órdenes | Pagos y Notificaciones | orden_id |
| PagoAprobado | Pagos | Órdenes y Notificaciones | orden_id |
| PagoRechazado | Pagos | Órdenes y Notificaciones | orden_id |
| BoletoEmitido | Notificaciones | Órdenes | orden_id |

Los esquemas fuente están en [schemas](schemas/). Cada cambio de estado y su evento se guardan en la misma
transacción. Si Kafka está detenido, el evento permanece PENDING en platform.outbox y el publicador lo reintenta.

Detalle de campos y flujo de publicación: [docs/contratos.md](docs/contratos.md).

---

## 6. Saga de compra y compensación

Órdenes actúa como orquestador. La compra sigue este flujo:

~~~mermaid
sequenceDiagram
  autonumber
  actor C as Comprador
  participant G as gRPC
  participant I as Inventario
  participant O as Órdenes
  participant K as Kafka / Outbox
  participant P as Pagos
  participant N as Notificaciones

  C->>G: ReservarAsiento
  G->>I: Actualización atómica LIBRE a RESERVADO
  I-->>K: ReservaCreada
  C->>G: CrearOrden
  G->>O: Validar reserva y crear PENDIENTE_PAGO
  O-->>K: OrdenCreada
  K->>P: OrdenCreada
  alt Pago aprobado
    P-->>K: PagoAprobado
    K->>O: PagoAprobado
    O->>I: ConfirmarReserva
    K->>N: PagoAprobado
    N-->>K: BoletoEmitido
    K->>O: BoletoEmitido
    O-->>C: Orden COMPLETADA
  else Pago rechazado
    P-->>K: PagoRechazado
    K->>O: PagoRechazado
    O->>I: LiberarReserva
    O-->>C: Orden CANCELADA
  else Expiración
    I-->>K: ReservaExpirada
    K->>O: ReservaExpirada
    O-->>C: Orden CANCELADA
  end
~~~

Estados del asiento:

~~~mermaid
stateDiagram-v2
  [*] --> LIBRE
  LIBRE --> RESERVADO: ReservarAsiento
  RESERVADO --> VENDIDO: PagoAprobado
  RESERVADO --> LIBRE: PagoRechazado o expiración
~~~

Estados de la orden:

~~~mermaid
stateDiagram-v2
  [*] --> PENDIENTE_PAGO
  PENDIENTE_PAGO --> PAGADA: PagoAprobado
  PAGADA --> COMPLETADA: BoletoEmitido
  PENDIENTE_PAGO --> CANCELADA: PagoRechazado
  PENDIENTE_PAGO --> CANCELADA: ReservaExpirada
  COMPLETADA --> [*]
  CANCELADA --> [*]
~~~

---

## 7. Pagos, Notificaciones y código QR

### 7.1 Pagos

Pagos consume OrdenCreada y decide el resultado según metodo_pago:

* TARJETA_OK: publica PagoAprobado.
* TARJETA_RECHAZADA: publica PagoRechazado.
* FONDOS_INSUFICIENTES: publica PagoRechazado.

El pago se registra en payments.pagos y el evento se guarda en el Outbox en la misma transacción.

### 7.2 Notificaciones

Notificaciones consume OrdenCreada para guardar un snapshot local. Cuando recibe PagoAprobado, verifica que la orden
continúe pendiente, genera el boleto y publica BoletoEmitido. Si llega un pago tardío para una orden cancelada, no
emite boleto.

### 7.3 Código QR

El campo codigo_qr contiene una imagen PNG como Data URL:

    data:image/png;base64,<imagen>

La imagen codifica el siguiente contenido:

    TKT1.<payload_base64_url>.<firma_hmac_sha256>

El payload contiene orden_id, evento_id, asiento_id y comprador_id. La firma utiliza HMAC-SHA256 y
QR_SIGNING_SECRET. El valor es determinista para una misma orden, por lo que repetir PagoAprobado no genera otro
boleto.

La Data URL se puede mostrar directamente en un cliente web con un elemento img. La imagen se genera en el módulo
Notificaciones con tamaño 256x256 y nivel de corrección de errores medio.

Prueba manual: consultar codigo_qr en notifications.boletos, decodificar el segmento Base64 y verificar la firma con
el secreto configurado en .env.

---

## 8. Idempotencia y cero sobreventa

### 8.1 Consumidores idempotentes

Cada consumidor utiliza un grupo Kafka y un prefijo Redis independiente. Redis reclama el evento con SET NX EX y,
al finalizar, lo marca como done. Si Redis se vacía, las restricciones únicas y el estado de PostgreSQL continúan
evitando duplicados:

* payments.pagos.orden_id es único.
* notifications.boletos.orden_id es único.
* El caso de uso comprueba el estado antes de producir efectos.

### 8.2 Cero sobreventa

Inventario actualiza el asiento con una sentencia atómica equivalente a:

    UPDATE ... SET estado = 'RESERVADO' WHERE id = ? AND estado = 'LIBRE'

Las solicitudes perdedoras reciben FAILED_PRECONDITION. La prueba de 200 solicitudes produjo un único OK y 199
rechazos, con un asiento reservado y sin duplicidad.

---

## 9. Runtime e infraestructura local

Docker Compose levanta:

* Monolito Go.
* PostgreSQL 16.
* Kafka en modo KRaft.
* Schema Registry.
* Redis 7.
* Keycloak con el realm ticketera.

El Dockerfile usa construcción multi-stage. Los servicios tienen healthchecks y dependencias ordenadas con
service_healthy. El arranque normal es:

~~~bash
docker compose up --build -d
docker compose ps
~~~

Configuración de referencia: [.env.example](.env.example). Manual de instalación: [docs/README.md](docs/README.md).

---

## 10. Observabilidad

Los logs del monolito usan formato JSON mediante slog. El correlation_id se propaga por:

1. Metadata de la llamada gRPC.
2. Metadata del evento.
3. Header Kafka.
4. Logs del Outbox y consumidores.

El health check estándar grpc.health.v1.Health se expone sin autenticación para separar disponibilidad de autorización.

Ejemplo para revisar logs:

~~~bash
docker compose logs --since=10m --no-color monolito | \
  rg "correlation_id|evento Kafka procesado|Evento publicado"
~~~

---

## 11. Pruebas y evidencias

### 11.1 Pruebas automatizadas

| Prueba | Comando | Resultado esperado |
|---|---|---|
| Unitarias | docker build --target builder -t fase1-builder . && docker run --rm fase1-builder go test ./... | Todos los paquetes pasan |
| Compra completa | ./tests/operacion.sh | Compra aprobada, rechazo, compensación y boleto |
| Duplicados | ./tests/operacion.sh | Un solo boleto por orden |
| Concurrencia | SOLICITUDES=200 ./tests/concurrencia.sh | 1 OK y 199 FAILED_PRECONDITION |
| Eventos Avro y Saga | ./tests/saga-simulada.sh | Duplicados y eventos fuera de orden controlados |

### 11.2 Evidencia obtenida

* Compra exitosa con PagoAprobado y BoletoEmitido.
* Pago rechazado con compensación de Inventario.
* Pago aprobado tardío sin boleto para una orden cancelada.
* Redis vacío sin generar efectos duplicados.
* Kafka detenido con eventos PENDING y recuperación posterior a SENT.
* Cambio de rol en Keycloak con PERMISSION_DENIED.
* Token inválido con UNAUTHENTICATED.
* Health check con estado SERVING.
* 200 solicitudes: 1 éxito, 199 rechazos y cero sobreventa.

Evidencia completa: [docs/evidencias-troubleshooting.md](docs/evidencias-troubleshooting.md).  
Guía de pruebas: [tests/README.md](tests/README.md).

### 11.3 Registro completo de ejecución

El registro crudo de una ejecución limpia se conserva en [docs/pruebasDeUso.txt](docs/pruebasDeUso.txt). La ejecución
incluye reconstrucción de Docker Compose, pruebas unitarias, health check gRPC, flujo real de Pagos y Notificaciones,
concurrencia, Saga, eventos duplicados y validación del QR generado.

Resultados registrados:

| Validación | Resultado |
|---|---|
| Tests unitarios Go | Todos los paquetes pasan |
| Health check gRPC | `SERVING` |
| Flujo real de compra | `OPERACION OK` |
| Concurrencia | 1 éxito y 199 rechazos, sin sobreventa |
| Saga | `SAGA OK` en los 7 escenarios |
| Imagen QR | PNG válido de 256×256 píxeles |

---

## 12. Registros de decisión arquitectónica

### ADR 01 – Monolito modular y arquitectura hexagonal

Se eligió un solo despliegue con módulos y puertos separados para reducir la complejidad de la Fase 1 y facilitar la
extracción de servicios en la Fase 2.

Documento: [docs/adr/ADR-01-monolito-hexagonal.md](docs/adr/ADR-01-monolito-hexagonal.md).

### ADR 02 – Estrategia contra la sobreventa

Se eligió un UPDATE atómico condicionado por estado LIBRE, respaldado por índices únicos y una reserva temporal de
diez minutos. Esta decisión no depende de Redis ni Kafka para mantener la corrección.

Documento: [docs/adr/ADR-02-sobreventa.md](docs/adr/ADR-02-sobreventa.md).

### ADR 03 – Saga orquestada

Órdenes coordina el flujo. Un pago rechazado libera la reserva y cancela la orden; una reserva expirada cancela una
orden pendiente. Los eventos y los consumidores son idempotentes.

Documento: [docs/adr/ADR-03-saga-orquestada.md](docs/adr/ADR-03-saga-orquestada.md).

### ADR 04 – Extracción en la Fase 2

Se extraerán primero Inventario y Pagos por su presión de escalamiento y por sus límites de integración y seguridad.

Documento: [docs/adr/ADR-04-extraccion-fase2.md](docs/adr/ADR-04-extraccion-fase2.md).

---

## 13. Manual de troubleshooting

### Kafka detenido

~~~bash
docker compose stop kafka
# crear una orden con grpcurl
docker compose exec -T postgres psql -U ticketera -d ticketera_db \
  -c "select topic,status from platform.outbox order by created_at desc limit 10;"
docker compose start kafka
~~~

Los eventos deben quedar PENDING mientras Kafka está detenido y pasar a SENT al recuperarlo.

### Redis vacío

~~~bash
docker compose exec -T redis redis-cli FLUSHDB
./tests/operacion.sh
~~~

La base de datos y las claves únicas deben impedir pagos o boletos duplicados.

### Keycloak modificado

Retirar temporalmente el rol comprador del usuario comprador1 desde el realm ticketera. Un endpoint protegido debe
responder PERMISSION_DENIED. Con un token inválido debe responder UNAUTHENTICATED. Restaurar el rol al terminar.

### Ráfaga de compras

~~~bash
SOLICITUDES=200 ./tests/concurrencia.sh
~~~

Solo una solicitud debe reservar el asiento.

---

## 14. Conclusiones

La Fase 1 entrega una ticketera modular capaz de coordinar reservas, órdenes, pagos y emisión de boletos sin
sobreventa. La arquitectura hexagonal mantiene el dominio separado de la infraestructura y permite una evolución
gradual hacia servicios independientes.

El patrón Outbox evita perder eventos cuando Kafka no está disponible. Avro y Schema Registry formalizan los contratos.
Redis y las restricciones únicas de PostgreSQL protegen la idempotencia. La Saga orquestada mantiene la compensación
cuando un pago es rechazado o una reserva expira.

Las pruebas ejecutadas cubren el flujo normal, fallos de pagos, eventos duplicados, Redis vacío, Kafka detenido,
cambios de roles en Keycloak, health check, correlación y concurrencia. La documentación técnica y las fuentes crudas
de los diagramas quedan dentro de la carpeta fase1.

---

## Anexos y archivos fuente

* [Código de Pagos](internal/payments)
* [Código de Notificaciones](internal/notifications)
* [Idempotencia Redis](internal/platform/idempotency)
* [Consumidor Kafka común](internal/platform/kafka)
* [Contrato gRPC](proto/ticketera.proto)
* [Health check gRPC](proto/health.proto)
* [Esquemas Avro](schemas)
* [Diagramas C4 y arquitectura](docs)
* [Pruebas](tests)
