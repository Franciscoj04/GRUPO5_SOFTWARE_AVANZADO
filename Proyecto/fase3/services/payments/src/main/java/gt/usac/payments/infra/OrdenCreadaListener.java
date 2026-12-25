package gt.usac.payments.infra;

import gt.usac.payments.app.OrdenCreadaHandler;
import gt.usac.payments.domain.PermanentException;
import org.apache.kafka.clients.consumer.ConsumerRecord;
import org.slf4j.Logger;
import org.slf4j.LoggerFactory;
import org.springframework.kafka.annotation.KafkaListener;
import org.springframework.kafka.support.Acknowledgment;
import org.springframework.stereotype.Component;

/**
 * Consumidor de OrdenCreada (grupo pagos-operacion). Ack manual inmediato:
 * - éxito o error permanente → ack
 * - error temporal → la excepción sube al DefaultErrorHandler (backoff exponencial, sin ack)
 */
@Component
public class OrdenCreadaListener {

    private static final Logger log = LoggerFactory.getLogger(OrdenCreadaListener.class);

    private final OrdenCreadaHandler handler;

    public OrdenCreadaListener(OrdenCreadaHandler handler) {
        this.handler = handler;
    }

    @KafkaListener(topics = "OrdenCreada", groupId = "pagos-operacion")
    public void onMessage(ConsumerRecord<String, byte[]> record, Acknowledgment ack) {
        try {
            handler.handle(record.value());
        } catch (PermanentException ex) {
            log.warn("OrdenCreada descartada (error permanente) partition={} offset={}: {}",
                    record.partition(), record.offset(), ex.getMessage());
        }
        ack.acknowledge();
    }
}
