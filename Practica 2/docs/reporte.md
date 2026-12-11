# Práctica 2 — Reporte comparativo: servicio gRPC de eventos en 4 runtimes

> Redactado a partir de los datos crudos de `results/raw/`. Las explicaciones de la sección 4 distinguen lo
> **comprobado** (con el experimento indicado, ver anexo en la sección 10) de lo que es **hipótesis**.
> **Nota sobre Go:** Go se midió dos veces. Los resultados oficiales (secciones 3 y 6) son los de la versión con
> `automaxprocs`; los anteriores, sin la corrección, se conservan en `results/extra/go-sin-automaxprocs/` y se comparan
> en la sección 5.
> Las tablas y gráficas salen de `results/summary/` (generado por `scripts/resumen.py`); si se repite alguna
> medición hay que volver a ejecutar `make resumen` y actualizar los números de este documento.

## 1. Resumen ejecutivo

Se implementó el mismo servicio gRPC de consulta de eventos (`ObtenerEvento`, `ListarEventos`) en Go, Rust,
.NET 8 y Spring Boot, cada uno con 1 vCPU y 512 MB, y se midió con ghz y k6 bajo las mismas condiciones.
Las 24 corridas oficiales (4 lenguajes × 2 escenarios × 3 repeticiones) terminaron con **0 % de errores**, y las
repeticiones son muy consistentes entre sí.

- **Go** (con `automaxprocs`) fue el de mayor throughput en ambos escenarios (~34 300 req/s en carga constante y
  ~20 900 req/s promedio en venta flash) y el de menor latencia en venta flash (p95 de 30 ms, p99 de 39 ms). Sin la
  corrección rendía 3 veces menos (11 600 req/s, p95 de 70 ms): Go 1.23 no respeta el límite de CPU del contenedor
  (sección 5).
- **Rust** tuvo la cola más corta en carga constante (p99 de 6,5 ms, frente a 43,6 ms de Go), la menor memoria
  (2,4 MiB en reposo, 36 MiB de pico en venta flash) y un rendimiento casi igual al de Go en carga constante
  (~31 600 req/s); en venta flash quedó segundo (~13 700 req/s, p95 de 58 ms).
- **.NET 8** quedó en un punto intermedio (~15 700 req/s, p95 de 34 ms), con 27 MiB en reposo y arranque de ~1,9 s.
- **Spring Boot** fue el más pesado: ~9 300 req/s, 113 MiB en reposo, 4,4 s de arranque y la imagen más grande
  (374 MB). Aun así no tuvo errores.
- **Recomendación para Inventario: Go** (sección 6), con Rust como alternativa si pesan más la latencia de
  cola sostenida y la memoria.

## 2. Metodología

### 2.1 Hardware y software

Todas las mediciones se hicieron en **una sola máquina**, con todo (servicios, ghz y k6) en el mismo host.
El detalle exacto de cada corrida queda en `results/raw/entorno.txt`.

| Elemento | Valor |
|---|---|
| CPU | AMD Ryzen 7 9800X3D (8 núcleos, 16 hilos) |
| RAM del equipo | 31,2 GB |
| Sistema | Windows 11 Pro; contenedores en Docker Desktop (VM Linux/WSL2) |
| Recursos de la VM de Docker | 16 CPU, ~15 GB (`docker info`) |
| Docker / Compose | 29.9.3 / 5.7.1 |
| ghz | v0.121.0 |
| k6 | v2.4.0 |
| Cliente de carga | En el mismo host (ver limitaciones, 2.6) |

Los 4 servicios corren con **1 vCPU y 512 MB** definidos en `docker-compose.yml` (`deploy.resources.limits`).

| Servicio | Runtime / versión | Librería gRPC | Imagen base final |
|---|---|---|---|
| Go | Go 1.23 + `go.uber.org/automaxprocs` 1.6.0 | `google.golang.org/grpc` 1.69.2 | `distroless/static-debian12:nonroot` |
| Rust | Rust 1.85, edición 2021 | `tonic` 0.12 + `tokio` 1.41 (multi-thread) | `distroless/cc-debian12:nonroot` |
| .NET 8 | .NET 8 (ASP.NET Core / Kestrel) | `Grpc.AspNetCore` 2.66.0 | `mcr.microsoft.com/dotnet/aspnet:8.0` |
| Spring Boot | Java 21, Spring Boot 3.3.5 | `grpc-java` 1.68.1 (starter `grpc-spring` 3.1.0) | `eclipse-temurin:21-jre-alpine` |

Spring corre con `-XX:+UseG1GC -XX:MaxRAMPercentage=70.0`. Las 4 imágenes ejecutan con usuario sin privilegios y
llevan etiqueta de versión `1.0.0`.

### 2.2 Servicio y datos

Contrato único `proto/evento.proto`; 1 000 eventos cargados en memoria al iniciar desde `data/eventos.json`;
`ListarEventos` devuelve siempre los primeros 50. Validación idéntica (`INVALID_ARGUMENT` si el id está vacío,
`NOT_FOUND` si no existe) y health check estándar `grpc.health.v1`.

### 2.3 Escenarios de carga

| Escenario | Herramienta | Parámetros |
|---|---|---|
| **1. Carga constante** | ghz | 100 solicitudes concurrentes durante 60 s; 10 conexiones TCP; método `ObtenerEvento`, rotando los 1 000 ids |
| **2. Venta flash** | k6 (`k6/net/grpc`) | Rampa de 0 a 500 VUs en 60 s, 30 s sostenidos y 10 s de bajada (100 s en total); 80 % `ObtenerEvento` (id aleatorio) y 20 % `ListarEventos` (verifica `total == 50`); sin tiempo de espera entre solicitudes |

Scripts: `benchmarks/ghz/constante.sh`, `benchmarks/k6/venta-flash.js`.

### 2.4 Protocolo de medición

Orquestado por `scripts/benchmark.sh` (un solo comando; `make bench`). Para cada lenguaje, **un servicio a la vez**:

1. Se levanta solo ese contenedor y se espera a que el health check responda `SERVING`.
2. **Reposo** de 15 s (se mide CPU y memoria).
3. **Calentamiento ghz** de 30 s (descartado) y **3 repeticiones** de 60 s, con 5 s de pausa entre ellas.
4. Se **reinicia** el contenedor (para que el escenario 2 parta de un estado limpio).
5. **Calentamiento k6** de 30 s a 100 VUs (descartado) y **3 repeticiones** de la rampa, con 5 s de pausa.
6. Se baja el servicio y se pasa al siguiente lenguaje.

Total: 24 corridas medidas + 8 calentamientos. Rust, .NET y Spring se midieron en una batería de ~40 minutos
(10:19–10:59). **Go se volvió a medir** después de aplicar `automaxprocs` (11:45–11:55) con exactamente el mismo
procedimiento; sus resultados anteriores se conservan aparte (sección 5).

### 2.5 Métricas y cómo se obtienen

| Métrica | Fuente |
|---|---|
| Latencia p50/p95/p99 | ghz: `latencyDistribution` del JSON. k6: `grpc_req_duration` (`med`, `p(95)`, `p(99)`) |
| Throughput | ghz: `rps`. k6: `iterations.rate` (**promedio de los 100 s**, incluye subida y bajada de la rampa) |
| Tasa de errores | ghz: respuestas con código distinto de `OK` / total. k6: métrica propia `tasa_errores` (status ≠ OK, excepciones o `total ≠ 50`) |
| CPU y memoria | `docker stats --no-stream` en bucle (~1 muestra cada 2 s), etiquetadas por fase. CPU 100 % = 1 vCPU |
| Arranque | Milisegundos desde `docker compose up -d` hasta que `grpc-health-probe` (vía `docker exec`) devuelve `SERVING`; 3 repeticiones |
| Tamaño de imagen | `docker image inspect --format '{{.Size}}'` (MB decimales) |

Resultados crudos: `results/raw/<lenguaje>/ghz-rep{1..3}.json`, `k6-rep{1..3}.json` (+ `.log`), `stats.csv`,
y `results/raw/{arranque,imagenes}.csv`.

### 2.6 Limitaciones que hay que tener presentes

- **Misma máquina para cliente y servidor.** ghz y k6 consumen CPU del mismo host; con 16 hilos hay margen, pero no es
  un aislamiento perfecto. Afecta por igual a los 4 servicios.
- **Docker Desktop en Windows** agrega la capa de red de la VM; los valores absolutos de latencia incluyen ese
  costo, igual para todos. Las **comparaciones relativas** son las que valen, no los números absolutos.
- **El tiempo de arranque incluye ~600 ms de piso** (creación del contenedor y costo de `docker exec`), igual
  para los 4. Por eso Go y Rust casi empatan en arranque.
- **Muestreo de recursos cada ~2 s:** sirve para promedios y picos gruesos, no para picos muy breves.
- **Las bases de las imágenes no son equivalentes** (distroless frente a Debian completo o Alpine con JRE), así que el
  tamaño de imagen compara el *paquete completo*, no solo el lenguaje.
- **Servicio en memoria, sin base de datos:** mide el servicio, pero un Inventario real dependerá de su almacenamiento
  (ver 6).
- **Posible techo del cliente.** A ~30 000 req/s o más, ghz y la red de Docker Desktop pueden limitar la medición: Go no llegó
  a saturar su CPU en carga constante (95 %) y Rust sí (102 %). La diferencia de ~9 % entre ambos en ese escenario no debe
  sobreinterpretarse.
- Una sola máquina, un solo día; no se corrió la máquina e2-medium opcional.

## 3. Resultados

Valores: media de las 3 repeticiones; entre corchetes, mínimo–máximo.

### 3.1 Escenario 1 — Carga constante (ghz, 100 concurrentes, 60 s)

| Lenguaje | req/s | p50 (ms) | p95 (ms) | p99 (ms) | Errores |
|---|---|---|---|---|---|
| Go | 34 338 [33 961–34 815] | 1,24 [1,22–1,25] | 3,28 [3,20–3,34] | 43,63 [43,57–43,72] | 0 % |
| Rust | 31 590 [31 455–31 675] | 2,70 [2,69–2,70] | 5,02 [4,98–5,06] | 6,46 [6,40–6,53] | 0 % |
| .NET 8 | 15 661 [14 697–16 144] | 3,51 [3,44–3,62] | 33,61 [33,27–34,19] | 56,58 [55,66–58,25] | 0 % |
| Spring Boot | 9 329 [9 270–9 407] | 6,47 [6,39–6,56] | 44,90 [42,96–46,11] | 49,98 [48,88–50,78] | 0 % |

![Latencia carga constante](../results/summary/graficas/latencia_ghz.png)

### 3.2 Escenario 2 — Venta flash (k6, rampa 0→500 VUs, 100 s)

| Lenguaje | req/s (prom.) | p50 (ms) | p95 (ms) | p99 (ms) | Errores |
|---|---|---|---|---|---|
| Go | 20 925 [20 890–20 948] | 15,27 [15,22–15,30] | 30,52 [30,44–30,58] | 38,97 [38,83–39,09] | 0 % |
| Rust | 13 673 [13 203–14 025] | 19,88 [19,09–21,29] | 57,83 [56,04–59,98] | 86,10 [74,76–95,80] | 0 % |
| .NET 8 | 9 188 [8 858–9 420] | 31,11 [29,98–32,39] | 79,78 [78,07–80,77] | 92,45 [91,46–93,04] | 0 % |
| Spring Boot | 5 343 [5 297–5 386] | 64,81 [64,10–65,19] | 106,24 [105,46–107,43] | 120,98 [118,34–124,80] | 0 % |

![Latencia venta flash](../results/summary/graficas/latencia_k6.png)

![Throughput](../results/summary/graficas/throughput.png)

### 3.3 Recursos (límite: 1 vCPU y 512 MiB)

| Lenguaje | Mem reposo (MiB) | Mem carga constante prom / pico | Mem venta flash prom / pico | CPU reposo | CPU carga constante | CPU venta flash |
|---|---|---|---|---|---|---|
| Go | 3,3 | 9,4 / 10,0 | 80,5 / 112,1 | 0,3 % | 95,0 % | 99,2 % |
| Rust | 2,4 | 5,4 / 8,8 | 30,9 / 36,1 | 0,3 % | 101,9 % | 99,9 % |
| .NET 8 | 27,2 | 77,0 / 88,3 | 120,7 / 149,1 | 0,1 % | 101,6 % | 100,6 % |
| Spring Boot | 113,3 | 145,9 / 147,3 | 167,5 / 183,1 | 0,8 % | 100,8 % | 99,9 % |

![Memoria](../results/summary/graficas/memoria.png)

![CPU](../results/summary/graficas/cpu.png)

Los 4 servicios casi saturan su vCPU bajo carga (95–101 %) y ninguno se acerca a los 512 MiB: **el factor limitante en
este benchmark es el CPU, no la memoria.** La diferencia está en cuánto trabajo útil logra cada uno con ese CPU.

### 3.4 Arranque y tamaño de imagen

| Lenguaje | Hasta `SERVING` (ms) | Imagen (MB) |
|---|---|---|
| Go | 707 [664–781] | 44,3 |
| Rust | 661 [646–684] | 58,1 |
| .NET 8 | 1 927 [1 886–1 976] | 344,2 |
| Spring Boot | 4 385 [4 372–4 396] | 374,3 |

![Arranque](../results/summary/graficas/arranque.png)

![Tamaño de imagen](../results/summary/graficas/imagen.png)

## 4. Análisis: por qué difieren los resultados

> Lo que sigue son **explicaciones coherentes con los datos**. Las que se comprobaron con un experimento aparte están
> marcadas como **Comprobado** (comandos en la sección 10); el resto son hipótesis y se indican como tales.

### 4.1 Rust — compilado a nativo, sin recolector de basura

- Es código nativo (AOT) sobre `tokio`, sin GC ni JIT. No hay pausas de recolección ni fase de calentamiento del
  compilador, lo que se refleja en la cola de latencia más corta en carga constante (p99 de 6,5 ms, frente a 43,6 ms
  de Go) y en una variación mínima entre repeticiones.
- La memoria es la menor (2,4 MiB en reposo, 36 MiB de pico con 500 VUs): se reserva solo lo necesario y se libera
  de forma determinista.
- **Comprobado:** `tokio` ajusta sus hilos a la cuota de CPU del contenedor. Con `--cpus 1` el proceso tiene **1 hilo
  de trabajo** (`tokio-rt-worker`); con `--cpus 4`, **4**. Por eso no sufre el problema de Go (sección 5).
- En venta flash Go lo supera (p95 de 30 ms frente a 58 ms) y su p99 varía más entre repeticiones (74,8–95,8 ms): con
  500 VUs sobre 1 vCPU el cuello de botella pasa a ser la **cola de espera**, no el servicio.
- Posible mejora no probada: reducir asignaciones por solicitud al convertir cada evento al mensaje protobuf.

### 4.2 Go — recolector concurrente y el límite de CPU

- Con la corrección (`automaxprocs`) Go es el de mayor throughput (34 300 req/s en carga constante, 20 900 req/s en venta
  flash) y el de menor p50 en carga constante (1,24 ms). En venta flash tiene la mejor cola (p95 30 ms, p99 39 ms).
- Sin la corrección tenía un p50 excelente pero un p95 y p99 de 70 y 90 ms: la firma del **throttling de CPU**
  (sección 5).
- **Comprobado: el GC no es el problema.** Con `GODEBUG=gctrace=1` y 15 s de carga constante hubo 1 329 recolecciones
  (~90 por segundo), con un heap vivo de ~1 MB (meta de 4 MB), pausas *stop-the-world* de como máximo 0,42 ms y un
  coste de GC de ~3 % de CPU. El GC concurrente de Go trabaja con un heap diminuto porque el catálogo son solo 1 000 eventos.
- La memoria en carga constante es baja (16 MiB), pero en venta flash llegó a 112 MiB de pico. Como el heap vivo es
  ~1 MB, el aumento no viene del catálogo: coincide con las 500 conexiones y goroutines activas (búferes y pilas).
  *Hipótesis no desglosada.*
- Tras la corrección persiste un p99 de ~43,6 ms en carga constante (sección 5).

### 4.3 .NET 8 — JIT por niveles y GC administrado

- .NET compila a código nativo en tiempo de ejecución (JIT por niveles): el arranque es más lento (1,9 s frente a
  0,66 s) y el código «caliente» se optimiza con el tiempo, por eso se hace el calentamiento de 30 s.
- **Comprobado:** el `runtimeconfig.json` publicado declara `"System.GC.Server": true`, es decir **GC de servidor**
  (es el valor por defecto de los proyectos web de .NET; el `.csproj` no lo cambia). El GC de servidor está pensado
  para varios núcleos y trabaja con heaps más grandes. Con 1 vCPU, según la documentación de .NET, el runtime recurre
  al GC de estación de trabajo; esto no se midió. Es una explicación posible de que el servicio use bastante más
  memoria que Go o Rust (27 MiB en reposo, 77 MiB bajo carga constante, 149 MiB de pico en venta flash).
- La primera repetición de ghz fue la más lenta (14 697 req/s frente a ~16 140 de las otras dos). Puede ser el JIT o el
  GC terminando de estabilizarse aunque hubo calentamiento previo, o simple variación; no se investigó.
- Respeta el límite de CPU del contenedor (.NET lee la cuota de cgroup), por eso no sufre el throttling de Go.
- Su p99 de 56,6 ms en carga constante es peor que el de Spring (50,0 ms) aunque su p50 y su throughput sean
  mejores: la cola larga puede venir de pausas del GC o de la compilación por niveles. *Hipótesis no verificada.*
- Posibles mejoras no probadas: `TieredPGO`, `ReadyToRun`, o fijar explícitamente el modo de GC.

### 4.4 Spring Boot — JVM con JIT (C1/C2) y G1

- **Comprobado (JVM bajo 1 CPU y 512 MB):** la JVM ve 1 CPU, compila con 2 hilos de JIT (`CICompilerCount = 2`), usa
  compilación por niveles, y calcula un **heap máximo de 360 MiB** (70 % de 512 MiB) con un **heap inicial de solo 8 MiB**.
- Como el heap inicial es pequeño, gran parte de los 113 MiB en reposo no es heap, sino memoria de la JVM (clases y
  metaspace, código compilado, pilas de hilos, estructuras del GC) y del contexto de Spring. No se desglosó con
  *Native Memory Tracking*.
- **Comprobado:** con 1 CPU y 512 MB la JVM elegiría por defecto el GC **Serial**; el `Dockerfile` fuerza **G1**
  (`-XX:+UseG1GC`), que es más pesado en memoria e hilos auxiliares para un contenedor tan pequeño. Probar Serial es una
  mejora posible que no se midió.
- El arranque de 4,4 s (6 veces el de Go o Rust) se explica de forma habitual por la carga de clases (el JAR
  pesa 31 MB), la inicialización del contexto de Spring y el calentamiento del intérprete y del JIT. No se perfiló.
- Su mediana es la más alta (6,5 ms en carga constante, 65 ms en venta flash) y su throughput el más bajo.
  Aun así su cola en carga constante (p99 de 50 ms) es mejor que la de Go y .NET.
- El pico medido fue de 183 MiB, muy por debajo del límite de 512 MiB.
- Los 374 MB de imagen incluyen el JRE 21 y el JAR con todas sus dependencias.
- Posibles mejoras no probadas: `-Xshare` (CDS), `-XX:TieredStopAtLevel=1`, GC Serial o la imagen nativa con GraalVM
  (opcional en el enunciado).

### 4.5 Tamaño de imagen

Go (44 MB) y Rust (58 MB) usan binarios estáticos o casi estáticos sobre imágenes *distroless*. .NET (344 MB) y
Spring (374 MB) empaquetan un runtime completo (ASP.NET Core o JRE). Recordar que las bases no son equivalentes (2.6).

## 5. Hallazgo: Go y el límite de CPU del contenedor (corregido y vuelto a medir)

**Observación.** En la primera batería Go tuvo p50 = 1,5 ms pero p95 = 70 ms y p99 = 90 ms, y rindió solo ~11 600 req/s,
bastante menos que .NET y Rust.

**Hipótesis.** Go 1.23 no respeta la cuota de CPU de cgroup: toma `GOMAXPROCS` = 16 (los CPU del host). Con 16 hilos
corriendo en paralelo, el servicio consume su cuota de 1 vCPU (por defecto 100 ms por período de 100 ms) en pocos
milisegundos y el kernel lo **pausa (throttling)** el resto del período. Las solicitudes que caen en la pausa
esperan del orden de decenas de milisegundos, lo que coincide con un p95 de ~70 ms y un p99 de ~90 ms.

**Comprobación previa** (`results/extra/go-gomaxprocs/`): mismo servicio y carga de ghz, solo con la variable
`GOMAXPROCS=1`: ~33 200 req/s y p95 de 3,5 ms. No se leyó directamente el contador de throttling del cgroup
(`cpu.stat`), por lo que el mecanismo exacto es la explicación más probable, no una medición directa.

**Corrección (`automaxprocs`).** `services/go/cmd/eventos/main.go` importa `go.uber.org/automaxprocs`
(declarado en `go.mod`, v1.6.0), que ajusta `GOMAXPROCS` a la cuota de CPU del contenedor al arrancar. Con `--cpus 1`
el servicio registra `maxprocs: Updating GOMAXPROCS=1: determined from CPU quota`; con `--cpus 0.5` usa el mínimo
permitido (1), así que con cuotas menores a 1 vCPU puede seguir habiendo *throttling*.

**Resultados antes y después** (misma batería, mismos parámetros, 3 repeticiones cada una; todos con 0 % de errores):

| Escenario | Versión | req/s | p50 (ms) | p95 (ms) | p99 (ms) |
|---|---|---|---|---|---|
| ghz (carga constante) | Antes (sin corregir) | 11 614 | 1,52 | 70,27 | 90,40 |
| ghz (carga constante) | **Después (`automaxprocs`)** | **34 338** | 1,24 | **3,28** | **43,63** |
| k6 (venta flash) | Antes (sin corregir) | 10 246 | 14,95 | 84,50 | 96,72 |
| k6 (venta flash) | **Después (`automaxprocs`)** | **20 925** | 15,27 | **30,52** | **38,97** |

Throughput ×3,0 (ghz) y ×2,0 (k6); p95 ÷21 (ghz) y ÷2,8 (k6). El resultado de `automaxprocs` coincide con el de la
comprobación con la variable (33 223 req/s, p95 de 3,5 ms).

![Go y GOMAXPROCS](../results/summary/graficas/go_gomaxprocs.png)

*Antes* = `results/extra/go-sin-automaxprocs/` · *Env* = `results/extra/go-gomaxprocs/` (2 repeticiones) ·
*Después* = `results/raw/go/` (resultados oficiales).

**Refuerzo de la hipótesis.** Al ensayar la guía de troubleshooting (sección 9) se bajó el límite de CPU de Rust a
0,5 vCPU: su p95 pasó de 4,7 ms a 50 ms con el throughput a la mitad. Es el mismo patrón de cola larga que mostró Go,
producido ahora por una cuota más baja: en ambos casos es *throttling* de la cuota de CPU.

**Lo que sigue sin explicarse: el p99 de ~43,6 ms de Go en carga constante.** Tras la corrección persiste, es
idéntico entre repeticiones (43,57–43,72 ms) y está muy por encima del de Rust (6,5 ms). Se descartaron varias causas:

| Hipótesis | Prueba (ghz, 15 s, 1 vCPU salvo indicación) | Resultado |
|---|---|---|
| Pausas del GC | `GODEBUG=gctrace=1` | Pausas ≤ 0,42 ms y GC ≈ 3 % de CPU: **descartada** |
| *Throttling* con ventanas de 100 ms | Mismo límite con período de 10 ms | p99 = 43,67 ms (sin cambio): **descartada** |
| Falta de paralelismo | 2 vCPU (`GOMAXPROCS=2`) | p99 = 44,11 ms y p95 sube a 40,8 ms: **descartada** |

Lo único que se observa es un valor casi constante de ~40–44 ms, que se parece a un retardo a nivel de red o de
control de flujo (por ejemplo, ACK retrasado de TCP), no a un coste de cómputo. **Es solo una sospecha**: se
requeriría una captura de paquetes para confirmarla. Queda registrada como limitación abierta del servicio Go; el
p99 de Rust y de Spring no muestra ese comportamiento.

## 6. Recomendación para el servicio de Inventario

**Recomendación: Go (con `automaxprocs`)**, con **Rust** como alternativa si pesan más la latencia de cola
sostenida y la memoria.

Justificación, con los datos oficiales:

1. **Mayor throughput en ambos escenarios** (34 300 req/s en carga constante, 20 900 req/s en venta flash) y **la mejor
   latencia en venta flash** (p95 de 30 ms y p99 de 39 ms, frente a 58 y 86 ms de Rust). La venta flash es el
   escenario más parecido al caso crítico de un Inventario: miles de usuarios consultando y reservando stock a la vez.
2. **Arranque rápido (0,7 s) e imagen pequeña (44 MB, la menor)**: favorece el escalado automático y los despliegues.
3. **Memoria baja en términos absolutos** (3 MiB en reposo, 112 MiB de pico con 500 VUs, un 22 % del límite).
4. **Menor costo de desarrollo y mantenimiento que Rust** (consideración del equipo, **no medida** en este benchmark).

Cuándo preferir **Rust**: su p99 en carga constante es mucho mejor (6,5 ms frente a 43,6 ms) y usa mucha menos
memoria (36 MiB de pico frente a 112 MiB). Si el Inventario tuviera un objetivo estricto de latencia de cola
bajo carga sostenida, o hubiera que concentrar muchas instancias por máquina, Rust sería la mejor elección.

Por qué no los otros:
- **.NET 8** rinde bien y es productivo, pero con cola de latencia mayor y mucha más memoria en reposo (27 MiB frente a 3 MiB).
- **Spring Boot** tiene el ecosistema más maduro, pero fue el más costoso en memoria, arranque, tamaño y throughput.

**Salvedades que el grupo debe pesar antes de decidir:**
- **La ventaja de Go depende de ajustar `GOMAXPROCS` al límite de CPU.** El servicio incluye `automaxprocs`, pero con
  cuotas menores a 1 vCPU el mínimo es 1 hilo y puede reaparecer el *throttling* (no se midió). Sin esa corrección, Go
  fue el segundo peor en carga constante.
- **El p99 de 43,6 ms de Go en carga constante no está explicado** (sección 5); conviene entenderlo antes de
  comprometer un objetivo de latencia de cola.
- **Go y Rust están cerca en carga constante** (34 300 frente a 31 600 req/s): con el posible techo del cliente (2.6),
  esa diferencia no es concluyente. La ventaja de Go en venta flash (20 900 frente a 13 700) sí es amplia.
- **El benchmark mide solo el servicio, en memoria.** Un Inventario real escribe en una base de datos (control de
  stock concurrente, transacciones); ahí el cuello de botella será el almacenamiento y las diferencias entre lenguajes
  se reducirán.
- Los datos son de una sola máquina; conviene confirmar con la corrida opcional en `e2-medium`.

Esta recomendación se basa solo en las mediciones de esta práctica y en las salvedades anteriores. Si el equipo ya domina
Rust, la diferencia de costo de desarrollo deja de ser un argumento a favor de Go y Rust pasa a ser una opción igual de
razonable.

## 7. Cómo reproducir

Desde `Practica 2/`, con Docker, `ghz`, `k6` y Python (con `matplotlib`) instalados:

```bash
bash scripts/benchmark.sh          # batería completa (~40 min): 4 lenguajes x 2 escenarios x 3 repeticiones
bash scripts/benchmark.sh go       # un solo lenguaje
QUICK=1 bash scripts/benchmark.sh  # prueba de humo (NO son mediciones), escribe en results/smoke/
python scripts/resumen.py          # tablas y gráficas desde results/raw
```

Con `make` (Linux o Git Bash con make instalado): `make bench`, `make bench-svc SVC=go`, `make smoke`, `make resumen`.
En Windows se usa Git Bash. Variables ajustables: `REPS`, `WARMUP_S`, `DURATION`, `CONC`, `RAMP`, `HOLD`, `DOWN`, `IDLE_S`.

## 8. Límites y trabajo futuro

- **Máquina `e2-medium` de Google Cloud:** no se ejecutó la corrida opcional. Confirmaría si el orden entre lenguajes se
  mantiene en otro hardware.
- **Cuotas menores a 1 vCPU en Go:** `automaxprocs` usa como mínimo 1 hilo; no se midió el efecto.
- **Mejoras no probadas** (sección 4): `TieredPGO` o `ReadyToRun` en .NET; GC Serial, CDS o GraalVM en Spring; reducir
  asignaciones por solicitud en Rust.
- **Origen del p99 de ~43,6 ms de Go** (sección 5): requiere una captura de paquetes.
- Si se modifica algún servicio, basta repetir solo ese lenguaje (`bash scripts/benchmark.sh <lenguaje>`) y regenerar con
  `python scripts/resumen.py`.

## 9. Guía de troubleshooting en vivo (ensayada)

Cada caso se ensayó en la máquina de las pruebas, con cargas **cortas** de ghz (10–15 s, 100 concurrentes sobre
`ObtenerEvento`). Son valores indicativos de una sola corrida, no mediciones del benchmark. En Git Bash de Windows hay
que exportar `MSYS_NO_PATHCONV=1` para que `docker exec ... /bin/...` no convierta la ruta.

| # | Cambio del auxiliar | Efecto observado | Diagnóstico | Corrección |
|---|---|---|---|---|
| A | CPU 1,0 → 0,5 vCPU (`docker update --cpus 0.5 <c>`) | Rust: 33 345 → 16 859 req/s (−49 %); p95 4,7 → 50,2 ms; p99 6,1 → 53,9 ms; `docker stats` ≈ 51 % | CPU topado en el nuevo límite; la cola sube por *throttling* | Subir `deploy.resources.limits.cpus` en el compose y `docker compose up -d <svc>` (o `docker update --cpus 1`): vuelve a 32 880 req/s y p95 4,8 ms |
| B | Memoria a 64 MB (`--memory 64m`) | Spring **muere por OOM** y no llega a `SERVING`; .NET, Rust y Go sí arrancan | `docker inspect --format '{{.State.OOMKilled}}' <c>` → `true`; el log de Spring se corta tras `Starting EventosApplication`; coherente con sus 113 MiB en reposo | Subir `memory` en el compose (≥ 256 MB) y recrear |
| C | Latencia de red de 50 ms | Rust: 32 558 → 1 507 req/s; p50 2,6 → 53,7 ms; p95 92 ms; 0 errores | Latencia alta con CPU baja = el problema no es el servicio; `tc qdisc show dev eth0` muestra `netem` | `tc qdisc del dev eth0 root` o recrear el contenedor |
| D1 | Falta el archivo de datos (`EVENTOS_DATA` incorrecto) | El contenedor **termina** (exit 1); nunca llega a `SERVING` | `docker logs`: «no se pudieron cargar los eventos» | Corregir la variable o el volumen |
| D2 | El health check apunta a otro puerto (servicio con `PORT=50099`) | Contenedor `running` pero `unhealthy`; el servicio **sí funciona** por su puerto real | `docker inspect --format '{{json .State.Health}}' <c>`: «failed to connect service ":50051" within 1s» | Alinear `PORT`, el puerto publicado y el probe |

Detalles útiles para explicar los resultados:
- **A:** al reducir la cuota a la mitad el throughput también se reduce a la mitad; el servicio no cambió, solo se le
  quita CPU, y por eso aparece el *throttling* (la misma causa del problema de Go, sección 5).
- **C:** con 100 solicitudes concurrentes y ~54 ms por solicitud, el throughput máximo es del orden de
  100 / 0,054 ≈ 1 850 req/s (ley de Little); se observaron 1 507. La latencia solo se aplicó de salida del contenedor.
  Comando usado: `docker run --rm --net container:<c> --cap-add NET_ADMIN alpine:3 sh -c "apk add -q iproute2-tc && tc qdisc add dev eth0 root netem delay 50ms"`.
- **D2:** el `HEALTHCHECK` de cada Dockerfile tiene el puerto escrito fijo (`-addr=:50051`, etc.), por eso cambiar
  solo la variable `PORT` rompe el health check sin romper el servicio: un caso realista para la calificación.

## 10. Anexo: comprobaciones técnicas (comandos)

Todas se hicieron con las imágenes del repositorio. En Git Bash de Windows, exportar `MSYS_NO_PATHCONV=1`.

```bash
# Rust: hilos de tokio (contenedor auxiliar que comparte el espacio de procesos)
docker run -d --name ts-rust --cpus 1 -e PORT=50052 ticketera-eventos-rust:1.0.0
docker run --rm --pid container:ts-rust alpine:3 sh -c 'for t in /proc/1/task/*; do cat $t/comm; done | sort | uniq -c'

# Go: recolecciones y pausas del GC
docker run -d --name ts-go --cpus 1 -p 50081:50051 -e GODEBUG=gctrace=1 ticketera-eventos-go:1.0.0
docker logs ts-go 2>&1 | grep '^gc '

# Go: p99 con otro periodo de cuota o con 2 vCPU
docker run -d --cpu-period 10000 --cpu-quota 10000 -p 50081:50051 ticketera-eventos-go:1.0.0
docker run -d --cpus 2 -p 50081:50051 ticketera-eventos-go:1.0.0

# .NET: modo de GC publicado
docker run --rm --entrypoint cat ticketera-eventos-dotnet:1.0.0 /app/Ticketera.DotnetService.runtimeconfig.json

# Spring: JVM efectiva bajo 1 CPU y 512 MB (con y sin G1 forzado)
docker run --rm --cpus 1 --memory 512m --entrypoint java ticketera-eventos-spring:1.0.0 \
  -XX:MaxRAMPercentage=70.0 -XX:+PrintFlagsFinal -version
```

Las pruebas de ghz de este anexo usan `benchmarks/ghz/obtener-evento.data.json`, 100 concurrentes y 15 s; son
comprobaciones puntuales, no parte de las 24 corridas oficiales.
