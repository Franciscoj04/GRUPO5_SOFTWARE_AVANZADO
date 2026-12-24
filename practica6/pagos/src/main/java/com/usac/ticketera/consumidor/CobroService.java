package com.usac.ticketera.consumidor;

import java.util.concurrent.ThreadLocalRandom;

import org.springframework.stereotype.Component;

/** Cobro simulado. Falla siempre si el asiento empieza con "FAIL" (para demostrar reintentos + DLQ). */
@Component
public class CobroService {

    public static class CobroException extends Exception {
        public CobroException(String message) {
            super(message);
        }
    }

    private final AppProperties props;

    public CobroService(AppProperties props) {
        this.props = props;
    }

    public void cobrar(Orden orden) throws CobroException {
        if (props.cobroDelayMs() > 0) {
            try {
                Thread.sleep(props.cobroDelayMs());
            } catch (InterruptedException e) {
                Thread.currentThread().interrupt();
                throw new CobroException("cobro interrumpido");
            }
        }
        if (orden.asiento() != null && orden.asiento().startsWith("FAIL")) {
            throw new CobroException("pasarela de pago rechazó el cobro de " + orden.ordenId());
        }
        if (props.failRate() > 0 && ThreadLocalRandom.current().nextDouble() < props.failRate()) {
            throw new CobroException("fallo aleatorio simulado de la pasarela");
        }
    }
}
