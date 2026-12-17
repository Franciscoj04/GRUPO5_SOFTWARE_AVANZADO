package com.usac.ticketera.consumidor;

import java.io.ByteArrayOutputStream;
import java.io.IOException;
import java.nio.ByteBuffer;
import java.nio.file.Files;
import java.nio.file.Path;

import org.apache.avro.Schema;
import org.apache.avro.generic.GenericDatumReader;
import org.apache.avro.generic.GenericDatumWriter;
import org.apache.avro.generic.GenericRecord;
import org.apache.avro.io.BinaryEncoder;
import org.apache.avro.io.DecoderFactory;
import org.apache.avro.io.EncoderFactory;
import org.springframework.beans.factory.annotation.Autowired;
import org.springframework.stereotype.Component;

/**
 * Wire format Confluent/Apicurio: byte mágico 0 + schema id (4 bytes) + Avro binario.
 * El esquema ESCRITOR se pide al registry por id; el LECTOR es siempre OrdenCreada v1,
 * por eso un evento v2 (con metodoPago) se lee sin romper al consumidor.
 */
@Component
public class AvroCodec {

    @FunctionalInterface
    public interface SchemaResolver {
        Schema writerSchema(int id) throws IOException;
    }

    public record Decoded(GenericRecord record, int writerId, Schema writerSchema) {
    }

    private final Schema readerSchema;
    private final SchemaResolver resolver;

    @Autowired
    public AvroCodec(AppProperties props, SchemaRegistryClient registry) throws IOException {
        this(parse(Files.readString(Path.of(props.schemaDir(), "OrdenCreada.avsc"))), registry);
    }

    public AvroCodec(Schema readerSchema, SchemaResolver resolver) {
        this.readerSchema = readerSchema;
        this.resolver = resolver;
    }

    public Decoded decode(byte[] data) throws IOException {
        if (data == null || data.length < 6 || data[0] != 0) {
            throw new IOException("mensaje sin wire format Avro (byte mágico/longitud inválidos)");
        }
        int id = ByteBuffer.wrap(data, 1, 4).getInt();
        Schema writer = resolver.writerSchema(id);
        GenericDatumReader<GenericRecord> reader = new GenericDatumReader<>(writer, readerSchema);
        GenericRecord record = reader.read(null, DecoderFactory.get().binaryDecoder(data, 5, data.length - 5, null));
        return new Decoded(record, id, writer);
    }

    public static byte[] encode(Schema schema, int schemaId, GenericRecord record) throws IOException {
        ByteArrayOutputStream out = new ByteArrayOutputStream();
        out.write(0);
        out.write(ByteBuffer.allocate(4).putInt(schemaId).array());
        BinaryEncoder encoder = EncoderFactory.get().binaryEncoder(out, null);
        new GenericDatumWriter<GenericRecord>(schema).write(record, encoder);
        encoder.flush();
        return out.toByteArray();
    }

    public static Schema parse(String text) {
        return new Schema.Parser().parse(text);
    }
}
