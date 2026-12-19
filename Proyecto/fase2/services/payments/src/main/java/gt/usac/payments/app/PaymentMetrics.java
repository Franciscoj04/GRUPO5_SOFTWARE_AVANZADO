package gt.usac.payments.app;

import gt.usac.payments.domain.EstadoPago;
import io.micrometer.core.instrument.Gauge;
import io.micrometer.core.instrument.MeterRegistry;
import io.micrometer.core.instrument.Timer;
import org.springframework.stereotype.Component;

import java.time.Duration;
import java.util.concurrent.TimeUnit;
import java.util.concurrent.atomic.AtomicInteger;
import java.util.concurrent.atomic.AtomicLong;

/**
 * Métricas Prometheus de Pagos (mismos buckets que inventory):
 * payments_processed_total{status,motivo}, payments_errors_total{type}, payments_dedup_hits_total,
 * payments_in_flight, payments_processing_duration_seconds, payments_count{state}, payments_outbox_pending.
 */
@Component
public class PaymentMetrics {

    private final MeterRegistry registry;
    private final Timer duration;
    private final AtomicInteger inFlight = new AtomicInteger();
    private final AtomicLong aprobados = new AtomicLong();
    private final AtomicLong rechazados = new AtomicLong();
    private final AtomicLong outboxPending = new AtomicLong();

    public PaymentMetrics(MeterRegistry registry) {
        this.registry = registry;
        this.duration = Timer.builder("payments.processing.duration")
                .description("Duración de procesar una OrdenCreada")
                .serviceLevelObjectives(
                        Duration.ofMillis(5), Duration.ofMillis(10), Duration.ofMillis(25),
                        Duration.ofMillis(50), Duration.ofMillis(100), Duration.ofMillis(250),
                        Duration.ofMillis(500), Duration.ofSeconds(1), Duration.ofMillis(2500),
                        Duration.ofSeconds(5))
                .register(registry);
        Gauge.builder("payments.in.flight", inFlight, AtomicInteger::get).register(registry);
        Gauge.builder("payments.count", aprobados, AtomicLong::get).tag("state", "APROBADO").register(registry);
        Gauge.builder("payments.count", rechazados, AtomicLong::get).tag("state", "RECHAZADO").register(registry);
        Gauge.builder("payments.outbox.pending", outboxPending, AtomicLong::get).register(registry);
    }

    public void processed(EstadoPago estado, String motivo) {
        String m = (motivo == null || motivo.isBlank()) ? "none" : motivo;
        registry.counter("payments.processed", "status", estado.name(), "motivo", m).increment();
    }

    public void error(String type) {
        registry.counter("payments.errors", "type", type).increment();
    }

    public void dedupHit() {
        registry.counter("payments.dedup.hits").increment();
    }

    public void enter() {
        inFlight.incrementAndGet();
    }

    public void exit() {
        inFlight.decrementAndGet();
    }

    public void record(long nanos) {
        duration.record(nanos, TimeUnit.NANOSECONDS);
    }

    public void updateGauges(long aprobados, long rechazados, long outboxPending) {
        this.aprobados.set(aprobados);
        this.rechazados.set(rechazados);
        this.outboxPending.set(outboxPending);
    }
}
