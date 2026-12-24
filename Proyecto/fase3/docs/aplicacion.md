# Módulo de Aplicación (Fase 3)

URL pública: PENDIENTE

## Flujo
1. El comprador inicia sesión en Keycloak (Authorization Code + PKCE S256).
2. Lista eventos, elige asiento, reserva y crea la orden.
3. La saga por Kafka aprueba el pago y emite el boleto con QR firmado (HMAC).
4. El personal escanea el QR y se llama ValidarBoleto. La clave primaria de notifications.validaciones
   garantiza un solo ingreso; el segundo intento responde ALREADY_EXISTS.

## Ejecución local (PowerShell, en fase3)
    $c = "-p","fase3","--env-file",".env","-f","monolito/docker-compose.yml","-f","local/compose.fase3.yml","-f","local/compose.detector.yml"
    docker compose @c up -d --build
    cd web; npm ci; npm run dev

## Despliegue
    helm upgrade --install borde helm/borde -n plataforma --set host=HOST --set email=CORREO --set web.image=REGISTRO/ticketera-web
    helm upgrade --install detector helm/detector -n aplicacion --set image=REGISTRO/ticketera-detector

Calibración en el clúster, con tráfico activo:

    kubectl -n aplicacion exec deploy/detector -- java -cp "/app/detector.jar:/app/lib/*" Detector capturar 180
    kubectl -n aplicacion exec deploy/detector -- java -cp "/app/detector.jar:/app/lib/*" Detector calibrar
    kubectl -n aplicacion rollout restart deploy/detector

## Pruebas
| Prueba | Resultado esperado |
|---|---|
| python local/probar_pkce.py | token solo con code_verifier |
| Compra desde la web | orden COMPLETADA con QR |
| Primer escaneo | ADMITIDO |
| Segundo escaneo | RECHAZADO, boleto ya usado |
| Latencia inyectada | log "anomalia detectada" |

## Archivos
- Diagrama: docs/diagrams/c4-nivel2-fase3.mmd
- Decisiones: docs/adr/ADR-11, ADR-12, ADR-14
- Calibración: docs/calibracion-rcf.md

## Git
Ramas: feature/fase3-qr-envoy, feature/fase3-web, feature/fase3-detector, feature/fase3-despliegue, docs/fase3-aplicacion.
Si el trabajo ya está en una sola rama, un PR con commits separados por tema es suficiente.
Cada PR indica qué cambia, cómo se probó y qué falta. Otro integrante lo revisa y aprueba.
El tag v3.0.0 se crea al final sobre main.
