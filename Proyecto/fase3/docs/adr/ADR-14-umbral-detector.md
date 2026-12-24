# ADR-14: Umbral y calibración del detector de anomalías

## Estado
Aceptado. Valores sujetos a recalibración en producción.

## Contexto
Se requiere detectar latencia inyectada en la compra sin etiquetas de entrenamiento y con pocas falsas alarmas.

## Decisión
Random Cut Forest en Java sobre la latencia media de Inventario. El umbral se deriva de tráfico normal:
score mayor que max(1.3; 1.1 x p99 del score) y latencia mayor que 1.5 x p99 de la latencia.
Parámetros y métricas se registran en MLflow. El umbral se recalcula al iniciar desde el CSV con semilla fija.

## Alternativas descartadas
- Umbral estático de latencia: no se adapta al entorno ni considera la forma de la serie.
- Media y desviación estándar: sensible a valores atípicos y supone una distribución estable.
- Solo el score del bosque: también alerta ante mejoras bruscas o variaciones irrelevantes.

## Consecuencias
- Reproducible a partir del CSV y los parámetros.
- Una latencia sostenida termina aprendida como normal; sirve para detectar el cambio, no su duración.
- Sin tráfico no hay muestras ni alertas.
- Si cambia la infraestructura, hay que recalibrar.
