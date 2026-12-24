package com.usac.ticketera.consumidor;

import java.util.concurrent.Callable;

import io.opentelemetry.api.trace.Span;
import io.opentelemetry.api.trace.SpanContext;
import io.opentelemetry.api.trace.StatusCode;
import io.opentelemetry.context.Scope;
import org.slf4j.MDC;

/** Ejecuta trabajo dentro de un span y copia trace_id y span_id al MDC para que salgan en los logs JSON. */
final class Trazas {

    private Trazas() {
    }

    /** Activa el span, registra la excepción si la hay y siempre lo cierra. */
    static <T> T enSpan(Span span, Callable<T> trabajo) throws Exception {
        String traceAnterior = MDC.get("trace_id");
        String spanAnterior = MDC.get("span_id");
        SpanContext contexto = span.getSpanContext();
        try (Scope ignored = span.makeCurrent()) {
            MDC.put("trace_id", contexto.getTraceId());
            MDC.put("span_id", contexto.getSpanId());
            return trabajo.call();
        } catch (Exception error) {
            span.recordException(error);
            span.setStatus(StatusCode.ERROR, error.getMessage() == null ? error.toString() : error.getMessage());
            throw error;
        } finally {
            restaurar("trace_id", traceAnterior);
            restaurar("span_id", spanAnterior);
            span.end();
        }
    }

    private static void restaurar(String clave, String valor) {
        if (valor == null) {
            MDC.remove(clave);
        } else {
            MDC.put(clave, valor);
        }
    }
}
