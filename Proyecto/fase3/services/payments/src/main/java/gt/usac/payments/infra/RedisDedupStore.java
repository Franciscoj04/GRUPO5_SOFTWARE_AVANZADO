package gt.usac.payments.infra;

import gt.usac.payments.app.DedupStore;
import org.slf4j.Logger;
import org.slf4j.LoggerFactory;
import org.springframework.beans.factory.annotation.Value;
import org.springframework.data.redis.core.StringRedisTemplate;
import org.springframework.stereotype.Component;

import java.time.Duration;

/**
 * Clave dedup:pagos-operacion:&lt;event_id&gt;. "processing" (lease corto) mientras se procesa, "done" (TTL 24 h) al terminar.
 * Fail-open: si Redis cae se procesa igual; la BD (UNIQUE event_id / orden_id) sigue evitando duplicados.
 */
@Component
public class RedisDedupStore implements DedupStore {

    private static final Logger log = LoggerFactory.getLogger(RedisDedupStore.class);
    private static final String PREFIX = "dedup:pagos-operacion:";

    private final StringRedisTemplate redis;
    private final Duration ttl;
    private final Duration lease;

    public RedisDedupStore(StringRedisTemplate redis,
                           @Value("${payments.dedup.ttl-seconds:86400}") long ttlSeconds,
                           @Value("${payments.dedup.lease-seconds:120}") long leaseSeconds) {
        this.redis = redis;
        this.ttl = Duration.ofSeconds(ttlSeconds);
        this.lease = Duration.ofSeconds(leaseSeconds);
    }

    @Override
    public Claim claim(String eventId) {
        try {
            Boolean acquired = redis.opsForValue().setIfAbsent(PREFIX + eventId, "processing", lease);
            if (Boolean.TRUE.equals(acquired)) {
                return Claim.ACQUIRED;
            }
            String value = redis.opsForValue().get(PREFIX + eventId);
            if ("done".equals(value)) {
                return Claim.DONE;
            }
            if (value == null) {
                return Claim.ACQUIRED; // expiró entre los dos comandos
            }
            return Claim.IN_PROGRESS;
        } catch (RuntimeException ex) {
            log.warn("Redis no disponible, se continúa sin dedup (fail-open): {}", ex.toString());
            return Claim.ACQUIRED;
        }
    }

    @Override
    public void markDone(String eventId) {
        try {
            redis.opsForValue().set(PREFIX + eventId, "done", ttl);
        } catch (RuntimeException ex) {
            log.warn("No se pudo marcar done en Redis: {}", ex.toString());
        }
    }

    @Override
    public void release(String eventId) {
        try {
            redis.delete(PREFIX + eventId);
        } catch (RuntimeException ex) {
            log.warn("No se pudo liberar la clave en Redis: {}", ex.toString());
        }
    }
}
