package com.usac.ticketera.consumidor;

import io.micrometer.core.instrument.Counter;
import io.micrometer.core.instrument.MeterRegistry;
import io.micrometer.core.instrument.Timer;
import org.springframework.stereotype.Component;

import java.time.Duration;
import java.util.concurrent.TimeUnit;

@Component
public class ObservabilityMetrics {

    private static final String SERVICE = "pagos";
    private static final String METHOD = "consumeOrdenCreada";
    private final MeterRegistry registry;
    private final Counter rejected;

    public ObservabilityMetrics(MeterRegistry registry) {
        this.registry = registry;
        this.rejected = Counter.builder("ticketera.pagos.rechazados")
                .description("Órdenes cuyo cobro terminó rechazado y se envió a DLQ.")
                .register(registry);
        // Series en cero desde el arranque: así rate() ve también el primer error.
        for (Resultado r : Resultado.values()) {
            peticiones(r);
            if (r.esError()) {
                errores(r);
            }
        }
    }

    private Counter peticiones(Resultado r) {
        return Counter.builder("ticketera.requests")
                .description("Mensajes OrdenCreada procesados.")
                .tags("service", SERVICE, "method", METHOD, "code", r.name())
                .register(registry);
    }

    private Counter errores(Resultado r) {
        return Counter.builder("ticketera.request.errors")
                .description("Mensajes rechazados, inválidos o con error de infraestructura.")
                .tags("service", SERVICE, "method", METHOD, "code", r.name())
                .register(registry);
    }

    public long start() {
        return System.nanoTime();
    }

    public void record(long started, Resultado resultado) {
        peticiones(resultado).increment();
        if (resultado.esError()) {
            errores(resultado).increment();
        }
        Timer.builder("ticketera.request.duration")
                .description("Duración de procesar mensajes de OrdenCreada.")
                .serviceLevelObjectives(
                        Duration.ofMillis(10), Duration.ofMillis(25), Duration.ofMillis(50),
                        Duration.ofMillis(100), Duration.ofMillis(250), Duration.ofMillis(500),
                        Duration.ofMillis(750), Duration.ofSeconds(1), Duration.ofMillis(1500),
                        Duration.ofSeconds(2), Duration.ofSeconds(3), Duration.ofSeconds(5), Duration.ofSeconds(10))
                .tags("service", SERVICE, "method", METHOD, "code", resultado.name())
                .register(registry)
                .record(System.nanoTime() - started, TimeUnit.NANOSECONDS);
    }

    public void rejected() {
        rejected.increment();
    }
}
