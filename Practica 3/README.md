## Práctica 3: productor de órdenes

El productor del integrante 2 está en productor/. Expone CrearOrden por gRPC
en el puerto 8080, registra OrdenCreada en Apicurio Registry y publica el
valor Avro en ordenes.creadas.

Desde la raíz del repositorio:

~~~bash
docker build -f "Practica 3/productor/Dockerfile" -t ticketera-productor:latest "Practica 3"
kind load docker-image ticketera-productor:latest --name ticketera-cluster
(cd "Practica 3" && ./install.sh)
~~~

La evolución de schemas se prueba con scripts/test-esquemas.sh; la
documentación de la compatibilidad está en docs/evolucion-esquema.md.
