# Plataforma e Infraestructura - Ticketera Fase 1

Documento consolidado de entrega: [DOCUMENTACION_FINAL_FASE1.md](../DOCUMENTACION_FINAL_FASE1.md).

Documentación técnica, manual de despliegue y registros de decisión arquitectónica (ADR) correspondientes al bloque de **Plataforma**.

---

## 1. Manual de Instalación y Ejecución

### Requisitos previos
* Docker y Docker Compose v2 instalados y en ejecución.
* Puertos libres en el host: `50051` (gRPC), `5433` (PostgreSQL), `6379` (Redis), `8080` (Keycloak), `8081` (Schema Registry) y `9094` (Kafka).

### Pasos de despliegue
1. Clonar el repositorio y ubicarse en la carpeta de la fase:
   ```bash
   cd fase1
   ```
2. (Opcional) Copiar la plantilla de variables de entorno si se desean personalizar credenciales:
   ```bash
   cp .env.example .env
   ```
3. Construir el monolito y levantar toda la infraestructura con un solo comando:
   ```bash
   docker compose up --build -d
   ```
4. Verificar que todos los servicios estén activos y en estado `healthy`:
   ```bash
   docker compose ps
   ```

### Servicios y credenciales disponibles
* **Monolito gRPC:** `localhost:50051` (con Health Check estándar `grpc.health.v1.Health`).
* **PostgreSQL 16:** `localhost:5433` — Base de datos: `ticketera_db`, Usuario: `ticketera`, Contraseña: `ticketera_pass` (esquemas: `catalog`, `inventory`, `orders`, `payments`, `notifications`, `platform`).
* **Keycloak (OIDC):** `http://localhost:8080` — Consola admin: `admin` / `admin`. Realm importado automáticamente: `ticketera`.
  * Usuarios de prueba (contraseña `1234` para todos): `comprador1` (rol `comprador`), `staff1` (rol `organizador-staff`), `admin1` (rol `administrador`).
* **Apache Kafka (KRaft):** `localhost:9094` (tópicos creados automáticamente: `ReservaCreada`, `ReservaExpirada`, `OrdenCreada`, `PagoAprobado`, `PagoRechazado`, `BoletoEmitido`).
* **Schema Registry:** `http://localhost:8081`
* **Redis 7:** `localhost:6379`

### Obtener token JWT de prueba
```bash
curl -s -X POST "http://localhost:8080/realms/ticketera/protocol/openid-connect/token" \
  -d "client_id=ticketera-client" \
  -d "username=comprador1" \
  -d "password=1234" \
  -d "grant_type=password"
```

---

## 2. Diagramas de Arquitectura (Modelo C4)
Los archivos fuente crudos se encuentran en esta misma carpeta:
* **Nivel 1 — Diagrama de Contexto:** [`c4-contexto.mmd`](./c4-contexto.mmd)
* **Nivel 2 — Diagrama de Contenedores:** [`c4-contenedores.mmd`](./c4-contenedores.mmd)

---

## 3. Registros de Decisión Arquitectónica (ADR)

### ADR 01: Estilo de Arquitectura (Monolito Modular con Arquitectura Hexagonal)
* **Estado:** Aceptado.
* **Contexto:** Se requiere construir una ticketera con cinco dominios (`catalog`, `inventory`, `orders`, `payments`, `notifications`) que pueda dividirse en microservicios en la Fase 2 sin reescribir la lógica de negocio.
* **Decisión:** Implementar un **Monolito Modular con Arquitectura Hexagonal** en Go, aislando cada dominio en paquetes independientes (`domain`, `application`, `adapters`) y asignando un esquema separado en PostgreSQL por módulo (`catalog`, `inventory`, `orders`, `payments`, `notifications`, más `platform` para Outbox).
* **Consecuencias:** Se evita la complejidad de red y múltiples despliegues durante la Fase 1, impidiendo al mismo tiempo el acoplamiento de tablas entre módulos para facilitar su extracción futura.

### ADR 04: Estrategia de Extracción de Módulos en Fase 2
* **Estado:** Aceptado.
* **Contexto:** En la Fase 2 el sistema evolucionará de un único despliegue monolítico hacia una arquitectura distribuida de servicios independientes.
* **Decisión:** Extraer en primer lugar los módulos de **Inventario** y **Pagos**.
* **Consecuencias:** **Inventario** podrá escalar horizontalmente de forma independiente para absorber los picos de concurrencia al abrirse una venta, mientras que **Pagos** quedará aislado por seguridad y para manejar la latencia variable de pasarelas externas sin bloquear el resto del sistema.

---

## 4. Capa de Aplicación (Catálogo, Inventario, Órdenes y Saga)
* [Arquitectura: hexagonal, secuencia de compra con compensación y estados](./arquitectura-aplicacion.md)
* [ADR 02 – Estrategia contra la sobreventa](./adr/ADR-02-sobreventa.md)
* [ADR 03 – Saga orquestada](./adr/ADR-03-saga-orquestada.md)
* [Referencia de los 5 contratos gRPC](./api-grpc.md)
* [Contratos de eventos Avro y guía para Pagos/Notificaciones](./contratos.md)
* [Pruebas](../tests/README.md)

## 5. Bloque Operación (integrante 3)

* [Pagos, Notificaciones, idempotencia, observabilidad y troubleshooting](./operacion.md)
* [Evidencias de troubleshooting](./evidencias-troubleshooting.md)
* [Registro completo de pruebas de uso](./pruebasDeUso.txt)
