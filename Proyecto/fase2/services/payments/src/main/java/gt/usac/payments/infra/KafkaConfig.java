package gt.usac.payments.infra;

import gt.usac.payments.domain.PermanentException;
import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.Configuration;
import org.springframework.kafka.listener.DefaultErrorHandler;
import org.springframework.util.backoff.ExponentialBackOff;

@Configuration
public class KafkaConfig {

    /**
     * Backoff exponencial 200 ms ×2 con tope de 2 s. Sin límite de intentos a propósito: si se agotaran,
     * el handler por defecto SALTARÍA el mensaje y se perdería un cobro. Los errores permanentes se
     * descartan antes (OrdenCreadaListener), así que aquí solo llegan fallas temporales (BD, registry...).
     */
    @Bean
    public DefaultErrorHandler kafkaErrorHandler() {
        ExponentialBackOff backOff = new ExponentialBackOff(200L, 2.0);
        backOff.setMaxInterval(2000L);
        DefaultErrorHandler handler = new DefaultErrorHandler(backOff);
        handler.addNotRetryableExceptions(PermanentException.class);
        return handler;
    }
}
