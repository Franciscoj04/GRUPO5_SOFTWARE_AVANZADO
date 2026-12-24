package com.usac.ticketera.consumidor;

import java.time.Duration;
import java.nio.charset.StandardCharsets;
import java.util.ArrayList;
import java.util.List;
import java.util.Map;
import java.util.Properties;

import jakarta.annotation.PreDestroy;
import org.apache.kafka.clients.consumer.ConsumerConfig;
import org.apache.kafka.clients.consumer.ConsumerRecord;
import org.apache.kafka.clients.consumer.ConsumerRecords;
import org.apache.kafka.clients.consumer.KafkaConsumer;
import org.apache.kafka.clients.consumer.OffsetAndMetadata;
import org.apache.kafka.common.header.Header;
import org.apache.kafka.common.header.Headers;
import org.apache.kafka.common.TopicPartition;
import org.apache.kafka.common.errors.WakeupException;
import org.apache.kafka.common.serialization.ByteArrayDeserializer;
import org.slf4j.MDC;
import org.slf4j.Logger;
import org.slf4j.LoggerFactory;
import io.opentelemetry.api.OpenTelemetry;
import io.opentelemetry.api.trace.Span;
import io.opentelemetry.api.trace.SpanKind;
import io.opentelemetry.api.trace.StatusCode;
import io.opentelemetry.api.trace.SpanContext;
import io.opentelemetry.context.Context;
import io.opentelemetry.context.propagation.TextMapGetter;
import io.opentelemetry.context.Scope;
import org.springframework.boot.context.event.ApplicationReadyEvent;
import org.springframework.context.event.EventListener;
import org.springframework.stereotype.Component;

/**
 * Consumer group "pagos". enable.auto.commit=false: el offset se confirma (commitSync) mensaje a mensaje
 * unicamente despues de que PagoProcessor termino sin error.
 */
@Component
public class PagoConsumer implements Runnable {

    private static final Logger log = LoggerFactory.getLogger(PagoConsumer.class);

    private final AppProperties props;
    private final PagoProcessor processor;
    private final OpenTelemetry telemetry;
    private final ObservabilityMetrics metrics;
    private volatile boolean running = true;
    private KafkaConsumer<byte[], byte[]> consumer;
    private Thread thread;

    public PagoConsumer(AppProperties props, PagoProcessor processor, OpenTelemetry telemetry,
                        ObservabilityMetrics metrics) {
        this.props = props;
        this.processor = processor;
        this.telemetry = telemetry;
        this.metrics = metrics;
    }

    private static final TextMapGetter<Headers> HEADER_GETTER = new TextMapGetter<>() {
        @Override
        public Iterable<String> keys(Headers carrier) {
            List<String> keys = new ArrayList<>();
            if (carrier != null) {
                for (Header header : carrier) {
                    keys.add(header.key());
                }
            }
            return keys;
        }

        @Override
        public String get(Headers carrier, String key) {
            if (carrier == null) {
                return null;
            }
            Header header = carrier.lastHeader(key);
            return header == null || header.value() == null
                    ? null
                    : new String(header.value(), StandardCharsets.UTF_8);
        }
    };

    @EventListener(ApplicationReadyEvent.class)
    public void start() {
        thread = new Thread(this, "pagos-consumer");
        thread.start();
    }

    public boolean started() {
        return thread != null;
    }

    public boolean isAlive() {
        return thread != null && thread.isAlive();
    }

    @Override
    public void run() {
        try {
            processor.init();
            Properties p = new Properties();
            p.put(ConsumerConfig.BOOTSTRAP_SERVERS_CONFIG, props.kafkaBrokers());
            p.put(ConsumerConfig.GROUP_ID_CONFIG, props.groupId());
            p.put(ConsumerConfig.ENABLE_AUTO_COMMIT_CONFIG, false);
            p.put(ConsumerConfig.AUTO_OFFSET_RESET_CONFIG, "earliest");
            p.put(ConsumerConfig.MAX_POLL_RECORDS_CONFIG, 10);
            p.put(ConsumerConfig.KEY_DESERIALIZER_CLASS_CONFIG, ByteArrayDeserializer.class.getName());
            p.put(ConsumerConfig.VALUE_DESERIALIZER_CLASS_CONFIG, ByteArrayDeserializer.class.getName());
            consumer = new KafkaConsumer<>(p);
            consumer.subscribe(List.of(props.topicEntrada()));
            log.info("[CONSUMER] grupo={} suscrito a {} (auto.commit=false)", props.groupId(), props.topicEntrada());

            while (running) {
                ConsumerRecords<byte[], byte[]> records = consumer.poll(Duration.ofSeconds(1));
                for (TopicPartition tp : records.partitions()) {
                    for (ConsumerRecord<byte[], byte[]> record : records.records(tp)) {
                        try {
                            procesarConTraza(record);
                            consumer.commitSync(Map.of(tp, new OffsetAndMetadata(record.offset() + 1)));
                        } catch (WakeupException e) {
                            throw e;
                        } catch (InterruptedException e) {
                            throw e;
                        } catch (Exception e) {
                            // Fallo de infraestructura: no se confirma; se vuelve a leer desde este offset.
                            log.error("[CONSUMER] error procesando {}-{}@{}: {} (se reintentara sin confirmar offset)",
                                    tp.topic(), tp.partition(), record.offset(), e.toString());
                            consumer.seek(tp, record.offset());
                            Thread.sleep(2000);
                            break;
                        }
                    }
                }
            }
        } catch (WakeupException | InterruptedException e) {
            log.info("[CONSUMER] apagando");
        } catch (Exception e) {
            log.error("[CONSUMER] error fatal", e);
        } finally {
            if (consumer != null) {
                consumer.close(Duration.ofSeconds(5));
            }
        }
    }

    private void procesarConTraza(ConsumerRecord<byte[], byte[]> record) throws Exception {
        Context parent = telemetry.getPropagators().getTextMapPropagator()
                .extract(Context.root(), record.headers(), HEADER_GETTER);
        Span span = telemetry.getTracer("pagos")
                .spanBuilder("pagos.consume.ordenes_creadas")
                .setParent(parent)
                .setSpanKind(SpanKind.CONSUMER)
                .setAttribute("messaging.system", "kafka")
                .setAttribute("messaging.destination.name", record.topic())
                .setAttribute("messaging.consumer.group", props.groupId())
                .startSpan();

        long started = metrics.start();
        String code = "OK";
        try (Scope ignored = span.makeCurrent()) {
            SpanContext sc = span.getSpanContext();
            MDC.put("trace_id", sc.getTraceId());
            MDC.put("span_id", sc.getSpanId());
            processor.procesar(record);
        } catch (Exception error) {
            code = "ERROR";
            span.recordException(error);
            span.setStatus(StatusCode.ERROR, error.getMessage() == null ? error.toString() : error.getMessage());
            throw error;
        } finally {
            metrics.record(started, code);
            MDC.remove("trace_id");
            MDC.remove("span_id");
            span.end();
        }
    }

    @PreDestroy
    void stop() throws InterruptedException {
        running = false;
        if (consumer != null) {
            consumer.wakeup();
        }
        if (thread != null) {
            thread.join(10_000);
        }
    }
}
