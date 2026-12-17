# Evolución del esquema OrdenCreada

El productor registra el subject OrdenCreada-value en la API compatible con
Confluent de Apicurio Registry. La infraestructura configura la compatibilidad
global como BACKWARD.

## Versión 1

schemas/OrdenCreada.avsc contiene los campos obligatorios del contrato:
ordenId, eventoId, asiento, monto, moneda, idempotencyKey y fecha.

## Versión 2 compatible

schemas/OrdenCreada_v2.avsc conserva los campos existentes y agrega:

~~~json
{ "name": "metodoPago", "type": ["null", "string"], "default": null }
~~~

El consumidor que usa la versión 1 puede seguir leyendo los eventos porque el
campo nuevo es opcional y tiene valor predeterminado null. El productor
selecciona esta versión con SCHEMA_VERSION=2.

## Cambio incompatible

scripts/test-esquemas.sh intenta registrar una variante que cambia monto de
double a string. El resultado esperado es HTTP 409, sin crear una nueva
versión del subject. Esto evidencia que la regla BACKWARD impide romper el
contrato que ya consumen los servicios.

## Ejecución y evidencia

Con el clúster y las imágenes levantadas:

~~~bash
cd "Practica 3"
./scripts/test-esquemas.sh
~~~

Para exigir que la prueba se ejecute solo cuando el consumidor ya esté
integrado:

~~~bash
REQUIRE_CONSUMER=1 ./scripts/test-esquemas.sh
~~~

La salida debe mostrar el registro de v1, el registro compatible de v2, una
respuesta de CrearOrden con schema=2 y el rechazo HTTP 409.
