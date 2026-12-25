package com.usac.ticketera.consumidor;

import java.util.List;

import jakarta.annotation.PreDestroy;
import org.slf4j.Logger;
import org.slf4j.LoggerFactory;
import org.springframework.stereotype.Component;
import redis.clients.jedis.JedisPooled;
import redis.clients.jedis.params.SetParams;

/**
 * Claves de idempotencia en Redis.
 *   idem:{key}          PROCESANDO:{epochMs} | COMPLETADO | FALLIDO   (TTL 24 h)
 *   cobros:count:{key}  número de cobros registrados para la clave (debe ser 1)
 *   cobros:total        cobros registrados en total
 */
@Component
public class IdempotencyStore {

    public enum Reserva { ADQUIRIDA, DUPLICADO, EN_CURSO }

    private static final Logger log = LoggerFactory.getLogger(IdempotencyStore.class);
    private static final String PROCESANDO = "PROCESANDO:";

    // Retoma una reserva vencida solo si nadie la cambió entre el GET y el SET.
    private static final String LUA_TAKEOVER =
            "if redis.call('GET', KEYS[1]) == ARGV[1] then "
                    + "redis.call('SET', KEYS[1], ARGV[2], 'EX', ARGV[3]) return 1 else return 0 end";
    // Marca COMPLETADO y registra el cobro de forma atómica.
    private static final String LUA_COMPLETAR =
            "redis.call('SET', KEYS[1], 'COMPLETADO', 'EX', ARGV[1]) "
                    + "redis.call('INCR', KEYS[2]) redis.call('INCR', 'cobros:total') return 1";

    private final JedisPooled redis;
    private final AppProperties props;

    public IdempotencyStore(AppProperties props) {
        this.props = props;
        this.redis = new JedisPooled(props.redisHost(), props.redisPort());
    }

    @PreDestroy
    void close() {
        redis.close();
    }

    public Reserva reservar(String idempotencyKey) {
        String key = key(idempotencyKey);
        String valor = PROCESANDO + System.currentTimeMillis();
        // SET key valor NX EX 86400
        if ("OK".equals(redis.set(key, valor, SetParams.setParams().nx().ex(props.ttlSeconds())))) {
            return Reserva.ADQUIRIDA;
        }
        String actual = redis.get(key);
        if (actual == null) {
            return Reserva.EN_CURSO; // expiró/borrada entre ambos comandos: reintentar
        }
        if (!actual.startsWith(PROCESANDO)) {
            return Reserva.DUPLICADO; // COMPLETADO o FALLIDO
        }
        long desde = Long.parseLong(actual.substring(PROCESANDO.length()));
        if (System.currentTimeMillis() - desde > props.leaseMs()) {
            Object ok = redis.eval(LUA_TAKEOVER, List.of(key), List.of(actual, valor, String.valueOf(props.ttlSeconds())));
            if (Long.valueOf(1L).equals(ok)) {
                log.warn("[IDEMPOTENCIA] reserva vencida de {} retomada (el consumidor anterior no terminó)", idempotencyKey);
                return Reserva.ADQUIRIDA;
            }
        }
        return Reserva.EN_CURSO;
    }

    public void completar(String idempotencyKey) {
        redis.eval(LUA_COMPLETAR, List.of(key(idempotencyKey), "cobros:count:" + idempotencyKey),
                List.of(String.valueOf(props.ttlSeconds())));
    }

    public void fallar(String idempotencyKey) {
        redis.set(key(idempotencyKey), "FALLIDO", SetParams.setParams().ex(props.ttlSeconds()));
    }

    /** Libera la reserva tras un error de infraestructura para que la redelivery pueda reintentar. */
    public void liberar(String idempotencyKey) {
        try {
            redis.del(key(idempotencyKey));
        } catch (RuntimeException e) {
            log.warn("[IDEMPOTENCIA] no se pudo liberar {}: {}", idempotencyKey, e.getMessage());
        }
    }

    private static String key(String idempotencyKey) {
        return "idem:" + idempotencyKey;
    }
}
