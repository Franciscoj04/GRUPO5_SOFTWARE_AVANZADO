# Calibración de Random Cut Forest

## Señal y datos

- Señal de entrada: latencia media en milisegundos de `ObtenerDisponibilidad` y `ReservarAsiento` en Inventario.
- Fuente: Prometheus; ventana de 30 segundos, consulta cada 5 segundos.
- Datos base versionados: [`services/anomaly-detector/calibracion.csv`](../services/anomaly-detector/calibracion.csv), con 180 muestras normales. Se usó tráfico sintético local.
- El CSV es un punto de partida reproducible. Para la evidencia final se vuelve a capturar la línea base desde el clúster antes de inyectar latencia.

## Parámetros del modelo

| Parámetro | Valor | Motivo |
|---|---:|---|
| Árboles | 50 | Estabiliza el score con consumo acotado para el nodo de la práctica. |
| Tamaño de muestra | 256 | Retiene contexto reciente para la señal de latencia. |
| Shingle | 4 | Considera cuatro lecturas consecutivas de la señal. |
| Calentamiento | 64 muestras | No evalúa el score inicial con el bosque vacío. |
| Semilla | 42 | Hace repetible la ejecución con el mismo CSV. |
| Intervalo | 5 segundos | Coincide con el intervalo de consulta de la señal. |

## Umbral

El detector marca anomalía si se cumplen ambas condiciones:

1. `score > max(1.3, 1.1 × p99(score normal))`; en la calibración local registrada: **1.406**.
2. `latencia_ms > 1.5 × p99(latencia normal)`; en la calibración local registrada: **12.64 ms**.

El piso de latencia evita alertar cuando el bosque observa una bajada rápida o un cambio pequeño que tenga un score alto, pero no representa una degradación para el comprador. Una latencia alta que se sostenga acabará entrando al modelo incremental como comportamiento normal; el RCF detecta el cambio inicial y se debe recalibrar si el tráfico normal cambia.

## Resultado local registrado

La evidencia guardada para el entorno local reporta **38.21 ms** y score **1.897**, por encima de ambos umbrales. Los números corresponden al registro local del 24/12/2026; no describen una corrida en GCP.

## Experimento MLflow

- Experimento: `ticketera-rcf`.
- Ejecución local registrada: `f998958f0db34911804fb296358a58fa`.
- UI local: `http://localhost:5000/#/experiments/1`.
- Artefacto: `calibracion.csv`; la ejecución también registra parámetros, umbral, piso de latencia y percentiles del score/latencia.

Para abrir el experimento del clúster con un reenvío local:

```bash
kubectl -n aplicacion port-forward svc/mlflow 5000:5000
```

Después de ejecutar la calibración en GCP, reemplaza el ID de ejecución local y registra en esta sección la fecha, el enlace de MLflow y las nuevas métricas. No presentes el ID local como evidencia de producción.

## Reproducción en el clúster

Con compras normales pasando por Envoy e Inventario:

```bash
kubectl -n aplicacion exec deploy/detector -- java -cp "/app/detector.jar:/app/lib/*" Detector capturar 180
kubectl -n aplicacion exec deploy/detector -- java -cp "/app/detector.jar:/app/lib/*" Detector calibrar
kubectl -n aplicacion rollout restart deploy/detector
```

El comando `capturar` guarda el CSV en el PVC del detector; `calibrar` registra un run nuevo en MLflow; el reinicio vuelve a entrenar en línea con el nuevo CSV. El entrypoint copia la línea base incluida en la imagen solo cuando el volumen aún no contiene datos.
