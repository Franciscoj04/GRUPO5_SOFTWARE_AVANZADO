package gt.usac.payments.domain;

/** Modelo anti-corrupción: lo que Pagos necesita de OrdenCreada (evento Avro de Fase 1). */
public record OrdenCreada(
        String eventId,
        String correlationId,
        long occurredAtMillis,
        String ordenId,
        String reservaId,
        String eventoId,      // string opaco: Pagos no interpreta el evento ni el asiento
        String asientoId,
        String compradorId,
        long montoCentavos,
        String moneda,
        String metodoPago) {
}
