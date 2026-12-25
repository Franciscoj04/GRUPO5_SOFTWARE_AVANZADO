import com.amazon.randomcutforest.RandomCutForest;
import com.sun.net.httpserver.HttpServer;
import java.io.IOException;
import java.net.InetSocketAddress;
import java.net.URI;
import java.net.URLEncoder;
import java.net.http.HttpClient;
import java.net.http.HttpRequest;
import java.net.http.HttpResponse;
import java.nio.charset.StandardCharsets;
import java.nio.file.Files;
import java.nio.file.Path;
import java.time.Instant;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.List;
import java.util.Locale;
import java.util.UUID;
import java.util.regex.Matcher;
import java.util.regex.Pattern;

/** Detector de anomalias de latencia. Modos: capturar, calibrar, detectar. */
public class Detector {
    static final int TREES = 50, SAMPLE = 256, SHINGLE = 4, WARMUP = 64;
    static final long SEED = 42;
    static final String PROM = env("PROM_URL", "http://prometheus:9090");
    static final String MLFLOW = env("MLFLOW_URL", "http://mlflow:5000");
    static final Path DATA = Path.of(env("DATA_FILE", "/data/calibracion.csv"));
    static final int INTERVAL = Integer.parseInt(env("INTERVAL_SECONDS", "5"));
    static final String QUERY = env("PROM_QUERY",
        "1000 * sum(rate(inventory_grpc_server_request_duration_seconds_sum{method=~\".*(ObtenerDisponibilidad|ReservarAsiento)\"}[30s]))"
        + " / sum(rate(inventory_grpc_server_request_duration_seconds_count{method=~\".*(ObtenerDisponibilidad|ReservarAsiento)\"}[30s]))");
    static final HttpClient HTTP = HttpClient.newHttpClient();

    static volatile double lastScore, lastLatency;
    static volatile long anomalies;

    record Model(RandomCutForest forest, double threshold, double floorMs, List<Double> scores) {
        double score(double ms) {
            float[] point = {(float) ms};
            double score = forest.getAnomalyScore(point);
            forest.update(point);
            return score;
        }

        boolean isAnomaly(double score, double ms) {
            return score > threshold && ms > floorMs;
        }
    }

    static Model train(List<Double> data) {
        if (data.size() < 2 * WARMUP) {
            throw new IllegalStateException("Se requieren al menos " + 2 * WARMUP + " muestras; hay " + data.size());
        }
        RandomCutForest forest = RandomCutForest.builder()
            .dimensions(SHINGLE).shingleSize(SHINGLE).internalShinglingEnabled(true)
            .numberOfTrees(TREES).sampleSize(SAMPLE).outputAfter(WARMUP).randomSeed(SEED).build();
        Model model = new Model(forest, 0, 0, new ArrayList<>());
        for (int i = 0; i < data.size(); i++) {
            double score = model.score(data.get(i));
            if (i >= WARMUP) model.scores().add(score);
        }
        double threshold = Math.max(1.3, 1.1 * quantile(model.scores(), 0.99));
        double floor = 1.5 * quantile(data, 0.99);
        return new Model(forest, threshold, floor, model.scores());
    }

    static double quantile(List<Double> values, double q) {
        double[] sorted = values.stream().mapToDouble(Double::doubleValue).sorted().toArray();
        return sorted[(int) Math.ceil(q * sorted.length) - 1];
    }

    static String send(String method, String url, String body) throws Exception {
        HttpRequest request = HttpRequest.newBuilder(URI.create(url)).timeout(java.time.Duration.ofSeconds(10))
            .header("Content-Type", "application/json")
            .method(method, body == null ? HttpRequest.BodyPublishers.noBody() : HttpRequest.BodyPublishers.ofString(body))
            .build();
        HttpResponse<String> response = HTTP.send(request, HttpResponse.BodyHandlers.ofString());
        if (response.statusCode() >= 300) throw new IOException(url + " HTTP " + response.statusCode() + " " + response.body());
        return response.body();
    }

    /** Devuelve NaN cuando no hay trafico en la ventana. */
    static double latency() throws Exception {
        String body = send("GET", PROM + "/api/v1/query?query=" + URLEncoder.encode(QUERY, StandardCharsets.UTF_8), null);
        Matcher m = Pattern.compile("\"value\":\\[[^,]+,\"([^\"]+)\"\\]").matcher(body);
        return m.find() && !m.group(1).equals("NaN") ? Double.parseDouble(m.group(1)) : Double.NaN;
    }

    static void log(String level, String message, String correlationId, String extra) {
        System.out.println("{\"time\":\"" + Instant.now() + "\",\"level\":\"" + level + "\",\"service\":\"anomaly-detector\""
            + ",\"msg\":\"" + message.replace('"', '\'') + "\",\"correlation_id\":\"" + correlationId + "\"" + extra + "}");
    }

    static void capture(int samples) throws Exception {
        Files.createDirectories(DATA.toAbsolutePath().getParent());
        List<String> lines = new ArrayList<>(List.of("latencia_ms"));
        while (lines.size() <= samples) {
            double ms = latency();
            if (!Double.isNaN(ms)) {
                lines.add(String.format(Locale.ROOT, "%.3f", ms));
                Files.write(Path.of(DATA + ".tmp"), lines);
            }
            log("INFO", "captura", "captura", ",\"muestras\":" + (lines.size() - 1));
            Thread.sleep(INTERVAL * 1000L);
        }
        Files.move(Path.of(DATA + ".tmp"), DATA, java.nio.file.StandardCopyOption.REPLACE_EXISTING);
    }

    static List<Double> read() throws IOException {
        return Files.readAllLines(DATA).stream().skip(1).map(Double::parseDouble).toList();
    }

    static String id(String json, String field) throws IOException {
        Matcher m = Pattern.compile("\"" + field + "\"\\s*:\\s*\"([^\"]+)\"").matcher(json);
        if (!m.find()) throw new IOException("Respuesta de MLflow sin " + field);
        return m.group(1);
    }

    static String kv(String key, Object value) {
        return "{\"key\":\"" + key + "\",\"value\":\"" + value + "\"}";
    }

    static String metric(String key, double value, long step) {
        return "{\"key\":\"" + key + "\",\"value\":" + value + ",\"step\":" + step + ",\"timestamp\":" + System.currentTimeMillis() + "}";
    }

    static void calibrate() throws Exception {
        List<Double> data = read();
        Model model = train(data);
        String api = MLFLOW + "/api/2.0/mlflow/";
        String experiment;
        try {
            experiment = id(send("GET", api + "experiments/get-by-name?experiment_name=ticketera-rcf", null), "experiment_id");
        } catch (IOException missing) {
            experiment = id(send("POST", api + "experiments/create", "{\"name\":\"ticketera-rcf\"}"), "experiment_id");
        }
        String run = id(send("POST", api + "runs/create",
            "{\"experiment_id\":\"" + experiment + "\",\"run_name\":\"calibracion\",\"start_time\":" + System.currentTimeMillis() + "}"), "run_id");
        List<String> params = List.of(kv("numero_arboles", TREES), kv("tamano_muestra", SAMPLE), kv("shingle", SHINGLE),
            kv("calentamiento", WARMUP), kv("semilla", SEED), kv("intervalo_segundos", INTERVAL), kv("muestras", data.size()));
        List<String> metrics = new ArrayList<>(List.of(
            metric("umbral", model.threshold(), 0), metric("piso_ms", model.floorMs(), 0),
            metric("score_p50", quantile(model.scores(), 0.5), 0), metric("score_p99", quantile(model.scores(), 0.99), 0),
            metric("latencia_p50_ms", quantile(data, 0.5), 0), metric("latencia_p99_ms", quantile(data, 0.99), 0)));
        for (int i = 0; i < model.scores().size() && i < 900; i++) metrics.add(metric("score", model.scores().get(i), i));
        send("POST", api + "runs/log-batch", "{\"run_id\":\"" + run + "\",\"params\":[" + String.join(",", params)
            + "],\"metrics\":[" + String.join(",", metrics) + "]}");
        send("PUT", MLFLOW + "/api/2.0/mlflow-artifacts/artifacts/" + experiment + "/" + run + "/artifacts/calibracion.csv",
            Files.readString(DATA));
        send("POST", api + "runs/update", "{\"run_id\":\"" + run + "\",\"status\":\"FINISHED\",\"end_time\":" + System.currentTimeMillis() + "}");
        log("INFO", "calibracion registrada", run, String.format(Locale.ROOT,
            ",\"umbral\":%.4f,\"piso_ms\":%.2f,\"experimento\":\"%s\"", model.threshold(), model.floorMs(), experiment));
    }

    static void serveMetrics() throws IOException {
        HttpServer server = HttpServer.create(new InetSocketAddress(9092), 0);
        server.createContext("/metrics", exchange -> {
            byte[] body = ("ticketera_anomaly_score " + lastScore + "\nticketera_anomaly_latency_ms " + lastLatency
                + "\nticketera_anomalies_total " + anomalies + "\n").getBytes(StandardCharsets.UTF_8);
            exchange.getResponseHeaders().set("Content-Type", "text/plain; version=0.0.4");
            exchange.sendResponseHeaders(200, body.length);
            exchange.getResponseBody().write(body);
            exchange.close();
        });
        server.start();
    }

    static void detect() throws Exception {
        serveMetrics();
        while (!Files.exists(DATA)) {
            log("INFO", "esperando calibracion", "inicio", "");
            Thread.sleep(30_000);
        }
        Model model = train(read());
        log("INFO", "detector listo", "inicio", String.format(Locale.ROOT, ",\"umbral\":%.4f,\"piso_ms\":%.2f", model.threshold(), model.floorMs()));
        while (true) {
            String correlationId = UUID.randomUUID().toString();
            try {
                double ms = latency();
                if (!Double.isNaN(ms)) {
                    double score = model.score(ms);
                    boolean anomaly = model.isAnomaly(score, ms);
                    lastLatency = ms;
                    lastScore = score;
                    if (anomaly) anomalies++;
                    log(anomaly ? "WARN" : "INFO", anomaly ? "anomalia detectada" : "muestra normal", correlationId,
                        String.format(Locale.ROOT, ",\"latencia_ms\":%.2f,\"score\":%.4f,\"umbral\":%.4f", ms, score, model.threshold()));
                }
            } catch (Exception e) {
                log("ERROR", "consulta fallida: " + e.getMessage(), correlationId, "");
            }
            Thread.sleep(INTERVAL * 1000L);
        }
    }

    static String env(String key, String fallback) {
        String value = System.getenv(key);
        return value == null || value.isBlank() ? fallback : value;
    }

    public static void main(String[] args) throws Exception {
        String mode = args.length > 0 ? args[0] : "detectar";
        switch (mode) {
            case "capturar" -> capture(args.length > 1 ? Integer.parseInt(args[1]) : 180);
            case "calibrar" -> calibrate();
            case "detectar" -> detect();
            default -> throw new IllegalArgumentException("Modo desconocido: " + mode + " " + Arrays.toString(args));
        }
    }
}
