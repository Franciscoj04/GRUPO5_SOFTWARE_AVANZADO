package gt.usac.payments.infra;

import gt.usac.payments.app.OutboxRepository;
import io.opentelemetry.api.trace.propagation.W3CTraceContextPropagator;
import io.opentelemetry.context.Context;
import org.springframework.jdbc.core.JdbcTemplate;
import org.springframework.stereotype.Repository;

import java.util.HashMap;
import java.util.List;
import java.util.Map;
import java.util.UUID;

@Repository
public class JdbcOutboxRepository implements OutboxRepository {

    private final JdbcTemplate jdbc;

    public JdbcOutboxRepository(JdbcTemplate jdbc) {
        this.jdbc = jdbc;
    }

    @Override
    public void save(String topic, String key, String correlationId, byte[] payload) {
        jdbc.update("INSERT INTO platform.outbox (id, topic, event_key, payload, correlation_id, status, traceparent) "
                        + "VALUES (?, ?, ?, ?, ?, 'PENDING', ?)",
                UUID.randomUUID(), topic, key, payload, correlationId, currentTraceparent());
    }

    @Override
    public List<OutboxRow> lockPending(int limit) {
        return jdbc.query(
                "SELECT id, topic, event_key, payload, correlation_id, traceparent FROM platform.outbox "
                        + "WHERE status = 'PENDING' ORDER BY created_at LIMIT ? FOR UPDATE SKIP LOCKED",
                (rs, n) -> new OutboxRow(
                        rs.getObject("id", UUID.class),
                        rs.getString("topic"),
                        rs.getString("event_key"),
                        rs.getBytes("payload"),
                        rs.getString("correlation_id"),
                        rs.getString("traceparent")),
                limit);
    }

    private static String currentTraceparent() {
        Map<String, String> carrier = new HashMap<>();
        W3CTraceContextPropagator.getInstance().inject(Context.current(), carrier, Map::put);
        return carrier.get("traceparent");
    }

    @Override
    public void markSent(List<UUID> ids) {
        if (ids.isEmpty()) {
            return;
        }
        jdbc.batchUpdate("UPDATE platform.outbox SET status = 'SENT' WHERE id = ?", ids, ids.size(),
                (ps, id) -> ps.setObject(1, id));
    }

    @Override
    public long countPending() {
        Long n = jdbc.queryForObject("SELECT count(*) FROM platform.outbox WHERE status = 'PENDING'", Long.class);
        return n == null ? 0 : n;
    }
}
