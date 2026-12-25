package gt.usac.payments.infra;

import gt.usac.payments.app.OutboxRepository;
import gt.usac.payments.app.PagoRepository;
import gt.usac.payments.app.PaymentMetrics;
import gt.usac.payments.domain.EstadoPago;
import org.slf4j.Logger;
import org.slf4j.LoggerFactory;
import org.springframework.scheduling.annotation.Scheduled;
import org.springframework.stereotype.Component;

import java.util.Map;

/** Refresca cada 5 s los gauges que salen de la BD (evita consultar Postgres en cada scrape). */
@Component
public class GaugeRefresher {

    private static final Logger log = LoggerFactory.getLogger(GaugeRefresher.class);

    private final PagoRepository pagos;
    private final OutboxRepository outbox;
    private final PaymentMetrics metrics;

    public GaugeRefresher(PagoRepository pagos, OutboxRepository outbox, PaymentMetrics metrics) {
        this.pagos = pagos;
        this.outbox = outbox;
        this.metrics = metrics;
    }

    @Scheduled(fixedDelay = 5000, initialDelay = 2000)
    public void refresh() {
        try {
            Map<EstadoPago, Long> counts = pagos.countByEstado();
            metrics.updateGauges(
                    counts.getOrDefault(EstadoPago.APROBADO, 0L),
                    counts.getOrDefault(EstadoPago.RECHAZADO, 0L),
                    outbox.countPending());
        } catch (RuntimeException ex) {
            log.warn("No se pudieron refrescar los gauges: {}", ex.toString());
        }
    }
}
