# Decisiones técnicas del productor

## ¿Por qué la clave Kafka es ordenId?

Kafka calcula la partición a partir de la clave. Usar ordenId hace que todos
los eventos de una misma orden vayan a la misma partición, por lo que el
consumidor conserva el orden relativo de esos eventos. Las órdenes distintas
sí pueden distribuirse entre las tres particiones de ordenes.creadas.

El productor envía la clave como bytes separados del valor Avro y configura el
cliente con enable.idempotence=true y acks=all. La idempotencia del productor
evita duplicados producidos por reintentos de la misma sesión; el consumidor
complementa esto con la clave de idempotencia en Redis para cubrir reentregas y
reinicios.
