package com.usac.ticketera.consumidor;

import org.springframework.boot.actuate.health.Health;
import org.springframework.boot.actuate.health.HealthIndicator;
import org.springframework.stereotype.Component;

/** Reporta DOWN si el hilo del consumidor murio, para que Kubernetes reinicie el pod. */
@Component
public class ConsumerHealthIndicator implements HealthIndicator {

    private final PagoConsumer consumer;

    public ConsumerHealthIndicator(PagoConsumer consumer) {
        this.consumer = consumer;
    }

    @Override
    public Health health() {
        // Antes de ApplicationReadyEvent el hilo aun no existe: se considera UP.
        return consumer.isAlive() || !consumer.started() ? Health.up().build() : Health.down().withDetail("consumer", "detenido").build();
    }
}
