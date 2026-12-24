package com.usac.ticketera.consumidor;

import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertNull;
import static org.junit.jupiter.api.Assertions.assertThrows;

import java.io.IOException;

import org.apache.avro.Schema;
import org.apache.avro.generic.GenericData;
import org.apache.avro.generic.GenericRecord;
import org.junit.jupiter.api.Test;

class AvroCodecTest {

    private static final String V1 = """
            {"type":"record","name":"OrdenCreada","namespace":"com.usac.ticketera.eventos","fields":[
             {"name":"ordenId","type":"string"},{"name":"eventoId","type":"string"},{"name":"asiento","type":"string"},
             {"name":"monto","type":"double"},{"name":"moneda","type":"string"},
             {"name":"idempotencyKey","type":"string"},{"name":"fecha","type":"string"}]}""";
    private static final String V2 = """
            {"type":"record","name":"OrdenCreada","namespace":"com.usac.ticketera.eventos","fields":[
             {"name":"ordenId","type":"string"},{"name":"eventoId","type":"string"},{"name":"asiento","type":"string"},
             {"name":"monto","type":"double"},{"name":"moneda","type":"string"},
             {"name":"idempotencyKey","type":"string"},{"name":"fecha","type":"string"},
             {"name":"metodoPago","type":["null","string"],"default":null}]}""";

    @Test
    void consumidorV1LeeEventoEscritoConV2() throws Exception {
        Schema v1 = AvroCodec.parse(V1);
        Schema v2 = AvroCodec.parse(V2);
        GenericRecord evento = new GenericData.Record(v2);
        evento.put("ordenId", "o-1");
        evento.put("eventoId", "e-1");
        evento.put("asiento", "A-1");
        evento.put("monto", 125.5);
        evento.put("moneda", "GTQ");
        evento.put("idempotencyKey", "idem-1");
        evento.put("fecha", "2026-12-16T00:00:00Z");
        evento.put("metodoPago", "VISA");

        byte[] wire = AvroCodec.encode(v2, 7, evento);
        AvroCodec codec = new AvroCodec(v1, id -> v2);
        AvroCodec.Decoded decoded = codec.decode(wire);

        Orden orden = Orden.from(decoded.record());
        assertEquals(7, decoded.writerId());
        assertEquals("o-1", orden.ordenId());
        assertEquals("idem-1", orden.idempotencyKey());
        assertEquals(125.5, orden.monto());
        assertNull(decoded.record().getSchema().getField("metodoPago"));
    }

    @Test
    void rechazaMensajeSinWireFormat() {
        AvroCodec codec = new AvroCodec(AvroCodec.parse(V1), id -> AvroCodec.parse(V1));
        assertThrows(IOException.class, () -> codec.decode("{\"json\":true}".getBytes()));
    }
}
