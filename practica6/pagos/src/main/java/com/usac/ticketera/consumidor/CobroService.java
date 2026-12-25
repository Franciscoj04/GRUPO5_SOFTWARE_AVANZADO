package com.usac.ticketera.consumidor;

import java.util.concurrent.ThreadLocalRandom;

import org.slf4j.Logger;
import org.slf4j.LoggerFactory;
import org.springframework.stereotype.Component;

/**
 * Cobro simulado. Falla siempre si el asiento empieza con "FAIL" (reintentos + DLQ) y admite la falla
 * controlada común: FAULT_ENABLED, FAULT_LATENCY_MS y FAULT_ERROR_RATE.
 */
@Component
public class CobroService {

    private static final Logger log = LoggerFactory.getLogger(CobroService.class);

    public static class CobroException extends Exception {
        public CobroException(String message) {
            super(message);
        }
    }

    private final AppProperties props;

    public CobroService(AppProperties props) {
        if (props.faultErrorRate() < 0 || props.faultErrorRate() > 1 || props.faultLatencyMs() < 0) {
            throw new IllegalArgumentException("FAULT_ERROR_RATE debe estar entre 0 y 1 y FAULT_LATENCY_MS no puede ser negativo");
        }
        this.props = props;
    }

    /** Se decide una vez por orden (no por intento) para que FAULT_ERROR_RATE sea la proporción de órdenes rechazadas. */
    public boolean sortearFalla() {
        return props.faultEnabled() && ThreadLocalRandom.current().nextDouble() < props.faultErrorRate();
    }

    public void cobrar(Orden orden, boolean fallaInyectada) throws CobroException, InterruptedException {
        if (props.faultEnabled() && props.faultLatencyMs() > 0) {
            log.warn("falla controlada: latencia artificial de {} ms en el cobro", props.faultLatencyMs());
            Thread.sleep(props.faultLatencyMs());
        }
        if (fallaInyectada) {
            throw new CobroException("falla controlada: error inyectado por FAULT_ERROR_RATE");
        }
        if (orden.asiento() != null && orden.asiento().startsWith("FAIL")) {
            throw new CobroException("pasarela de pago rechazó el cobro de " + orden.ordenId());
        }
    }
}
