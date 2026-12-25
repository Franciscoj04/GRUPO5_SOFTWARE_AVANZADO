package gt.usac.payments.app;

import java.util.List;
import java.util.UUID;

public interface OutboxRepository {

    record OutboxRow(UUID id, String topic, String key, byte[] payload, String correlationId,
                     String traceparent) {
        public OutboxRow(UUID id, String topic, String key, byte[] payload, String correlationId) {
            this(id, topic, key, payload, correlationId, null);
        }
    }

    /** Inserta en platform.outbox (status PENDING) dentro de la transacción del llamador. */
    void save(String topic, String key, String correlationId, byte[] payload);

    /** Bloquea hasta {@code limit} filas PENDING con FOR UPDATE SKIP LOCKED (varias réplicas sin duplicar). */
    List<OutboxRow> lockPending(int limit);

    void markSent(List<UUID> ids);

    long countPending();
}
