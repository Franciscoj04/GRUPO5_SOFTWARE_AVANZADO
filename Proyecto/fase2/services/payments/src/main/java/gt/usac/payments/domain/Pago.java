package gt.usac.payments.domain;

import java.time.Instant;

public record Pago(
        String id,
        String eventId,
        String ordenId,
        long montoCentavos,
        String moneda,
        EstadoPago estado,
        String motivo,
        String detalle,
        String correlationId,
        Instant creadoEn) {
}
