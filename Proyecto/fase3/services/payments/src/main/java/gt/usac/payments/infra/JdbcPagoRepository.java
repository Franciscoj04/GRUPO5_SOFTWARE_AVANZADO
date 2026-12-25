package gt.usac.payments.infra;

import gt.usac.payments.app.PagoRepository;
import gt.usac.payments.domain.EstadoPago;
import gt.usac.payments.domain.Pago;
import org.springframework.jdbc.core.JdbcTemplate;
import org.springframework.jdbc.core.RowMapper;
import org.springframework.stereotype.Repository;

import java.sql.Timestamp;
import java.util.EnumMap;
import java.util.List;
import java.util.Map;
import java.util.Optional;

@Repository
public class JdbcPagoRepository implements PagoRepository {

    private static final String COLS =
            "id, event_id, orden_id, monto_centavos, moneda, estado, motivo, detalle, correlation_id, creado_en";

    private static final RowMapper<Pago> MAPPER = (rs, n) -> new Pago(
            rs.getString("id"),
            rs.getString("event_id"),
            rs.getString("orden_id"),
            rs.getLong("monto_centavos"),
            rs.getString("moneda"),
            EstadoPago.valueOf(rs.getString("estado")),
            rs.getString("motivo"),
            rs.getString("detalle"),
            rs.getString("correlation_id"),
            rs.getTimestamp("creado_en").toInstant());

    private final JdbcTemplate jdbc;

    public JdbcPagoRepository(JdbcTemplate jdbc) {
        this.jdbc = jdbc;
    }

    @Override
    public Optional<Pago> findByOrdenForUpdate(String ordenId) {
        return jdbc.query("SELECT " + COLS + " FROM payments.pagos WHERE orden_id = ? FOR UPDATE", MAPPER, ordenId)
                .stream().findFirst();
    }

    @Override
    public boolean insertIfAbsent(Pago p) {
        int rows = jdbc.update(
                "INSERT INTO payments.pagos (" + COLS + ") VALUES (?,?,?,?,?,?,?,?,?,?) ON CONFLICT DO NOTHING",
                p.id(), p.eventId(), p.ordenId(), p.montoCentavos(), p.moneda(), p.estado().name(),
                p.motivo(), p.detalle(), p.correlationId(), Timestamp.from(p.creadoEn()));
        return rows == 1;
    }

    @Override
    public Map<EstadoPago, Long> countByEstado() {
        Map<EstadoPago, Long> result = new EnumMap<>(EstadoPago.class);
        List<Map<String, Object>> rows =
                jdbc.queryForList("SELECT estado, count(*) AS c FROM payments.pagos GROUP BY estado");
        for (Map<String, Object> row : rows) {
            result.put(EstadoPago.valueOf((String) row.get("estado")), ((Number) row.get("c")).longValue());
        }
        return result;
    }
}
