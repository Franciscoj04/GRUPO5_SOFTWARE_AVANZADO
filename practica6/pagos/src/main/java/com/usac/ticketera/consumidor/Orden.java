package com.usac.ticketera.consumidor;

import org.apache.avro.generic.GenericRecord;

/** Evento OrdenCreada leído con el esquema lector v1. */
public record Orden(String ordenId, String eventoId, String asiento, double monto,
                    String moneda, String idempotencyKey, String fecha) {

    public static Orden from(GenericRecord r) {
        return new Orden(str(r, "ordenId"), str(r, "eventoId"), str(r, "asiento"),
                ((Number) r.get("monto")).doubleValue(), str(r, "moneda"),
                str(r, "idempotencyKey"), str(r, "fecha"));
    }

    private static String str(GenericRecord r, String field) {
        Object v = r.get(field);
        return v == null ? null : v.toString();
    }
}
