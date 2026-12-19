package gt.usac.payments.app;

import gt.usac.payments.domain.OrdenCreada;

import java.util.Map;

/** Avro en formato Confluent: 0x00 + 4 bytes schemaId + datos. Subject = "&lt;Tópico&gt;-value". */
public interface EventCodec {

    byte[] encode(String topic, Map<String, Object> fields);

    OrdenCreada decodeOrdenCreada(byte[] message);
}
