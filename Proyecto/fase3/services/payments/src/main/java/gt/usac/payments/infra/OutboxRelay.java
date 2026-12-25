package gt.usac.payments.infra;

import gt.usac.payments.app.OutboxRepository;
import io.opentelemetry.api.trace.propagation.W3CTraceContextPropagator;
import io.opentelemetry.context.Context;
import io.opentelemetry.context.Scope;
import io.opentelemetry.context.propagation.TextMapGetter;
import org.apache.kafka.clients.producer.ProducerRecord;
import org.slf4j.Logger;
import org.slf4j.LoggerFactory;
import org.springframework.beans.factory.annotation.Value;
import org.springframework.kafka.core.KafkaTemplate;
import org.springframework.kafka.support.SendResult;
import org.springframework.scheduling.annotation.Scheduled;
import org.springframework.stereotype.Component;
import org.springframework.transaction.support.TransactionTemplate;

import java.nio.charset.StandardCharsets;
import java.util.ArrayList;
import java.util.List;
import java.util.Map;
import java.util.UUID;
import java.util.concurrent.CompletableFuture;
import java.util.concurrent.ExecutionException;
import java.util.concurrent.TimeUnit;
import java.util.concurrent.TimeoutException;

/**
 * Publica platform.outbox → Kafka. FOR UPDATE SKIP LOCKED permite varias réplicas sin duplicar trabajo;
 * acks=all + idempotencia en el productor; solo se marca SENT lo que Kafka confirmó (at-least-once).
 */
@Component
public class OutboxRelay {

    private static final Logger log = LoggerFactory.getLogger(OutboxRelay.class);

    private final OutboxRepository outbox;
    private final KafkaTemplate<String, byte[]> kafka;
    private final TransactionTemplate tx;
    private final int batchSize;

    public OutboxRelay(OutboxRepository outbox, KafkaTemplate<String, byte[]> kafka, TransactionTemplate tx,
                       @Value("${payments.outbox.batch-size:50}") int batchSize) {
        this.outbox = outbox;
        this.kafka = kafka;
        this.tx = tx;
        this.batchSize = batchSize;
    }

    @Scheduled(fixedDelayString = "${payments.outbox.interval-ms:200}")
    public void tick() {
        try {
            relayOnce();
        } catch (RuntimeException ex) {
            log.warn("Outbox relay falló, se reintenta: {}", ex.toString());
        }
    }

    private static Context stored(String traceparent) {
        if (traceparent == null) {
            return Context.current();
        }
        return W3CTraceContextPropagator.getInstance().extract(Context.root(), Map.of("traceparent", traceparent),
                new TextMapGetter<Map<String, String>>() {
                    @Override
                    public Iterable<String> keys(Map<String, String> carrier) {
                        return carrier.keySet();
                    }

                    @Override
                    public String get(Map<String, String> carrier, String key) {
                        return carrier.get(key);
                    }
                });
    }

    void relayOnce() {
        tx.executeWithoutResult(status -> {
            List<OutboxRepository.OutboxRow> rows = outbox.lockPending(batchSize);
            if (rows.isEmpty()) {
                return;
            }
            List<CompletableFuture<SendResult<String, byte[]>>> futures = new ArrayList<>();
            for (OutboxRepository.OutboxRow row : rows) {
                ProducerRecord<String, byte[]> record = new ProducerRecord<>(row.topic(), row.key(), row.payload());
                if (row.correlationId() != null) {
                    record.headers().add("correlation_id", row.correlationId().getBytes(StandardCharsets.UTF_8));
                }
                // El agente crea el span de publicacion como hijo del contexto guardado en el outbox.
                try (Scope ignored = stored(row.traceparent()).makeCurrent()) {
                    futures.add(kafka.send(record));
                }
            }
            List<UUID> sent = new ArrayList<>();
            for (int i = 0; i < rows.size(); i++) {
                try {
                    futures.get(i).get(5, TimeUnit.SECONDS);
                    sent.add(rows.get(i).id());
                } catch (InterruptedException ex) {
                    Thread.currentThread().interrupt();
                    break;
                } catch (ExecutionException | TimeoutException ex) {
                    log.warn("Kafka no disponible, se reintenta luego (topic={}): {}", rows.get(i).topic(), ex.toString());
                    break; // conserva el orden: lo que sigue se reenvía en el próximo tick
                }
            }
            outbox.markSent(sent);
        });
    }
}
