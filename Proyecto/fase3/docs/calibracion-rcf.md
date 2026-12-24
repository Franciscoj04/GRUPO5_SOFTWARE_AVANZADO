# Calibración del Random Cut Forest

## Datos
- Señal: latencia media (ms) de ObtenerDisponibilidad y ReservarAsiento en Inventario, ventana de 30 s, leída de Prometheus.
- 180 muestras, una cada 5 s, con tráfico sintético (`local/trafico.py`), en entorno local.
- Archivo: `services/anomaly-detector/calibracion.csv`.

## Parámetros
| Parámetro | Valor |
|---|---|
| Árboles | 50 |
| Tamaño de muestra | 256 |
| Shingle | 4 |
| Calentamiento | 64 muestras |
| Semilla | 42 |

## Umbral
Hay anomalía solo si se cumplen las dos condiciones:

1. score > max(1.3; 1.1 x percentil 99 del score normal) = **1.406**
2. latencia > 1.5 x percentil 99 de la latencia normal = **12.64 ms**

La segunda condición descarta caídas de latencia y variaciones de pocos milisegundos.

## Resultados (24/12/2026, local)
| Caso | Latencia | Score | Resultado |
|---|---|---|---|
| Alerta observada | 38.21 ms | 1.897 | anomalía detectada |

Pendiente: anexar una muestra de tráfico normal y el valor máximo durante la inyección de 300 ms.

## Experimento en MLflow
- Experimento `ticketera-rcf`, ejecución `f998958f0db34911804fb296358a58fa`.
- Enlace local: http://localhost:5000/#/experiments/1
- Pendiente: repetir la calibración en producción y actualizar valores y enlace.
