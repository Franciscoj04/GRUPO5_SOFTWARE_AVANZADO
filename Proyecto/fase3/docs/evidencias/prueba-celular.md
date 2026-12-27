# Prueba desde el celular (25/12/2026)

Compra con `comprador1` y validación con `staff1` en https://34-41-161-200.sslip.io. Hora de Guatemala.

| Hora | Resultado | Código gRPC | correlation_id |
|---|---|---|---|
| 13:09:16 | Primer escaneo: admitido | `OK` | `a223a0d2-068f-4c35-8fb2-e6c87381dc79` |
| 13:09:23 | Segundo escaneo: rechazado | `AlreadyExists` | `2f6b3d1b-f193-43bc-a45e-fcfc858ebd38` |

Fuente: registros del monolito, método `ValidarBoleto`. Capturas: [QR](qr.jpeg) y [rechazo](rechazado.jpeg), con datos móviles 5G.
El mensaje de rechazo muestra la hora del primer uso (19:09:16 UTC), que coincide con el escaneo admitido.
