package gt.usac.payments.app;

import gt.usac.payments.domain.EstadoPago;
import gt.usac.payments.domain.OrdenCreada;
import gt.usac.payments.domain.Pago;
import gt.usac.payments.domain.PermanentException;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;

import org.slf4j.Logger;
import org.slf4j.LoggerFactory;
import org.slf4j.MDC;
import java.time.Clock;
import java.time.Instant;
import java.util.LinkedHashMap;
import java.util.Map;
import java.util.Optional;
import java.util.UUID;

/**
 * Cobro simulado. Guarda el pago y el evento (PagoAprobado / PagoRechazado) en el Outbox
 * dentro de la MISMA transacción.
 */
@Service
public class PaymentService {

    private static final Logger log = LoggerFactory.getLogger(PaymentService.class);

    public static final String TOPIC_APROBADO = "PagoAprobado";
    public static final String TOPIC_RECHAZADO = "PagoRechazado";

    public static final String METODO_OK = "TARJETA_OK";
    public static final String METODO_RECHAZADA = "TARJETA_RECHAZADA";
    public static final String METODO_FONDOS = "FONDOS_INSUFICIENTES";
    public static final String MOTIVO_ERROR_TECNICO = "ERROR_TECNICO";

    private final PagoRepository pagos;
    private final OutboxRepository outbox;
    private final EventCodec codec;
    private final Clock clock;

    public PaymentService(PagoRepository pagos, OutboxRepository outbox, EventCodec codec, Clock clock) {
        this.pagos = pagos;
        this.outbox = outbox;
        this.codec = codec;
        this.clock = clock;
    }

    /**
     * @return el pago creado, o vacío si la orden/evento ya se había procesado (reentrega).
     * @throws PermanentException si la orden tiene datos inválidos (no se reintenta).
     */
    @Transactional
    public Optional<Pago> process(OrdenCreada e) {
        if (isBlank(e.ordenId()) || e.montoCentavos() <= 0 || isBlank(e.moneda())) {
            throw new PermanentException("orden creada con datos inválidos para pagos");
        }
        if (pagos.findByOrdenForUpdate(e.ordenId()).isPresent()) {
            return Optional.empty();
        }

        Instant now = clock.instant();
        String correlation = isBlank(e.correlationId()) ? UUID.randomUUID().toString() : e.correlationId();
        String metodo = e.metodoPago() == null ? "" : e.metodoPago();

        EstadoPago estado;
        String motivo = "";
        String detalle = "";
        if (metodo.isEmpty() || METODO_OK.equals(metodo)) {
            estado = EstadoPago.APROBADO;
        } else if (METODO_RECHAZADA.equals(metodo)) {
            estado = EstadoPago.RECHAZADO;
            motivo = METODO_RECHAZADA;
            detalle = "la tarjeta fue rechazada por el emisor";
        } else if (METODO_FONDOS.equals(metodo)) {
            estado = EstadoPago.RECHAZADO;
            motivo = METODO_FONDOS;
            detalle = "fondos insuficientes para completar el cobro";
        } else {
            estado = EstadoPago.RECHAZADO;
            motivo = MOTIVO_ERROR_TECNICO;
            detalle = "método de pago no soportado";
        }

        Pago pago = new Pago(UUID.randomUUID().toString(), e.eventId(), e.ordenId(), e.montoCentavos(),
                e.moneda(), estado, motivo, detalle, correlation, now);
        if (!pagos.insertIfAbsent(pago)) {
            return Optional.empty();
        }

        Map<String, Object> doc = new LinkedHashMap<>();
        doc.put("event_id", UUID.randomUUID().toString());
        doc.put("correlation_id", correlation);
        doc.put("occurred_at", now.toEpochMilli());
        doc.put("pago_id", pago.id());
        doc.put("orden_id", e.ordenId());
        String topic;
        if (estado == EstadoPago.APROBADO) {
            topic = TOPIC_APROBADO;
            doc.put("monto_centavos", e.montoCentavos());
            doc.put("moneda", e.moneda());
        } else {
            topic = TOPIC_RECHAZADO;
            doc.put("motivo", motivo);
            doc.put("detalle", detalle);
        }
        // Si el evento no cumple su esquema, la excepción revierte toda la transacción.
        byte[] payload = codec.encode(topic, doc);
        outbox.save(topic, e.ordenId(), correlation, payload);
        try (MDC.MDCCloseable ignored = MDC.putCloseable("correlation_id", correlation)) {
            log.info("pago procesado: orden_id={} resultado={}", e.ordenId(), estado);
        }
        return Optional.of(pago);
    }

    private static boolean isBlank(String s) {
        return s == null || s.isBlank();
    }
}
