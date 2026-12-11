package com.ticketera.eventos.store;

import com.fasterxml.jackson.annotation.JsonIgnoreProperties;
import com.fasterxml.jackson.core.type.TypeReference;
import com.fasterxml.jackson.databind.ObjectMapper;
import eventos.v1.EventoOuterClass.Evento;
import org.springframework.stereotype.Component;

import java.io.File;
import java.io.IOException;
import java.time.OffsetDateTime;
import java.time.format.DateTimeParseException;
import java.util.ArrayList;
import java.util.HashMap;
import java.util.List;
import java.util.Map;

@Component
public class EventoStore {

    public static final int EXPECTED_EVENT_COUNT = 1000;
    public static final int LIST_SIZE = 50;

    private final Map<String, Evento> byId;
    private final List<Evento> ordered;
    private final List<Evento> first50;

    public EventoStore() {
        String dataPath = System.getenv().getOrDefault("EVENTOS_DATA", "/app/data/eventos.json");
        File file = new File(dataPath);
        if (!file.exists() || !file.isFile()) {
            throw new IllegalStateException("No se pudo leer el archivo de eventos: " + dataPath);
        }

        ObjectMapper mapper = new ObjectMapper();
        List<EventRecord> records;
        try {
            records = mapper.readValue(file, new TypeReference<>() {});
        } catch (IOException e) {
            throw new IllegalStateException("No se pudo decodificar " + dataPath, e);
        }

        if (records == null || records.size() != EXPECTED_EVENT_COUNT) {
            int actual = records == null ? 0 : records.size();
            throw new IllegalStateException(
                    "Se esperaban " + EXPECTED_EVENT_COUNT + " eventos y se recibieron " + actual);
        }

        Map<String, Evento> map = new HashMap<>(records.size());
        List<Evento> list = new ArrayList<>(records.size());

        for (int i = 0; i < records.size(); i++) {
            EventRecord r = records.get(i);
            validateRecord(r, i);

            if (map.containsKey(r.id)) {
                throw new IllegalStateException("Evento \"" + r.id + "\" repetido en posición " + i);
            }

            Evento evento = Evento.newBuilder()
                    .setId(r.id)
                    .setNombre(r.nombre)
                    .setArtista(r.artista)
                    .setLugar(r.lugar)
                    .setCiudad(r.ciudad)
                    .setFecha(r.fecha)
                    .setCategoria(r.categoria)
                    .setPrecio(r.precio)
                    .setCapacidad(r.capacidad)
                    .setDisponible(r.disponible)
                    .build();

            map.put(r.id, evento);
            list.add(evento);
        }

        this.byId = Map.copyOf(map);
        this.ordered = List.copyOf(list);
        this.first50 = List.copyOf(list.subList(0, Math.min(LIST_SIZE, list.size())));

        System.out.println("Catálogo cargado en Spring Boot con " + this.ordered.size() + " eventos");
    }

    private static void validateRecord(EventRecord r, int index) {
        if (r == null
                || isEmpty(r.id)
                || isEmpty(r.nombre)
                || isEmpty(r.artista)
                || isEmpty(r.lugar)
                || isEmpty(r.ciudad)
                || isEmpty(r.categoria)
                || isEmpty(r.fecha)) {
            throw new IllegalStateException(
                    "Evento en posición " + index + ": los campos de identidad y descripción son obligatorios");
        }

        try {
            OffsetDateTime.parse(r.fecha);
        } catch (DateTimeParseException e) {
            throw new IllegalStateException(
                    "Evento en posición " + index + ": fecha \"" + r.fecha + "\" no está en RFC3339", e);
        }

        if (Double.isNaN(r.precio) || Double.isInfinite(r.precio) || r.precio < 0.0) {
            throw new IllegalStateException(
                    "Evento en posición " + index + ": el precio no puede ser negativo");
        }

        if (r.capacidad <= 0) {
            throw new IllegalStateException(
                    "Evento en posición " + index + ": la capacidad debe ser positiva");
        }
    }

    private static boolean isEmpty(String value) {
        return value == null || value.isEmpty();
    }

    public Evento findById(String id) {
        return byId.get(id);
    }

    public List<Evento> getFirst50() {
        return first50;
    }

    public int size() {
        return ordered.size();
    }

    @JsonIgnoreProperties(ignoreUnknown = true)
    private static class EventRecord {
        public String id;
        public String nombre;
        public String artista;
        public String lugar;
        public String ciudad;
        public String fecha;
        public String categoria;
        public double precio;
        public int capacidad;
        public boolean disponible;
    }
}
