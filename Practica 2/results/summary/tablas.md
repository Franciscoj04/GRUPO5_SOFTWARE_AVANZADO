# Resumen de resultados (generado por scripts/resumen.py)

Valores: media de las 3 repeticiones; entre corchetes, minimo-maximo.


## Escenario 1 - carga constante (ghz, 100 concurrentes, 60 s)

| Lenguaje | req/s | p50 (ms) | p95 (ms) | p99 (ms) | Errores (%) |
|---|---|---|---|---|---|
| Go | 34,338 [33,961-34,815] | 1.24 [1.22-1.25] | 3.28 [3.20-3.34] | 43.63 [43.57-43.72] | 0.000 |
| Rust | 31,590 [31,455-31,675] | 2.70 [2.69-2.70] | 5.02 [4.98-5.06] | 6.46 [6.40-6.53] | 0.000 |
| .NET 8 | 15,661 [14,697-16,144] | 3.51 [3.44-3.62] | 33.61 [33.27-34.19] | 56.58 [55.66-58.25] | 0.000 |
| Spring Boot | 9,329 [9,270-9,407] | 6.47 [6.39-6.56] | 44.90 [42.96-46.11] | 49.98 [48.88-50.78] | 0.000 |


## Escenario 2 - venta flash (k6, rampa 0-500 VUs, 100 s en total)

`req/s` es el promedio de toda la prueba (incluye rampa de subida y de bajada).


| Lenguaje | req/s prom. | p50 (ms) | p95 (ms) | p99 (ms) | Errores (%) |
|---|---|---|---|---|---|
| Go | 20,925 [20,890-20,948] | 15.27 [15.22-15.30] | 30.52 [30.44-30.58] | 38.97 [38.83-39.09] | 0.000 |
| Rust | 13,673 [13,203-14,025] | 19.88 [19.09-21.29] | 57.83 [56.04-59.98] | 86.10 [74.76-95.80] | 0.000 |
| .NET 8 | 9,188 [8,858-9,420] | 31.11 [29.98-32.39] | 79.78 [78.07-80.77] | 92.45 [91.46-93.04] | 0.000 |
| Spring Boot | 5,343 [5,297-5,386] | 64.81 [64.10-65.19] | 106.24 [105.46-107.43] | 120.98 [118.34-124.80] | 0.000 |


## Recursos (docker stats, ~1 muestra cada 2 s; CPU 100 % = 1 vCPU)

| Lenguaje | Mem reposo (MiB) | Mem carga ghz prom/pico (MiB) | Mem carga k6 prom/pico (MiB) | CPU reposo (%) | CPU ghz prom (%) | CPU k6 prom (%) |
|---|---|---|---|---|---|---|
| Go | 3.3 | 9.4 / 10.0 | 80.5 / 112.1 | 0.3 | 95.0 | 99.2 |
| Rust | 2.4 | 5.4 / 8.8 | 30.9 / 36.1 | 0.3 | 101.9 | 99.9 |
| .NET 8 | 27.2 | 77.0 / 88.3 | 120.7 / 149.1 | 0.1 | 101.6 | 100.6 |
| Spring Boot | 113.3 | 145.9 / 147.3 | 167.5 / 183.1 | 0.8 | 100.8 | 99.9 |


## Arranque e imagen

| Lenguaje | Hasta SERVING (ms) | Tamano de imagen (MB) |
|---|---|---|
| Go | 707 [664-781] | 44.3 |
| Rust | 661 [646-684] | 58.1 |
| .NET 8 | 1,927 [1,886-1,976] | 344.2 |
| Spring Boot | 4,385 [4,372-4,396] | 374.3 |


## Go: antes y despues de la correccion de GOMAXPROCS (ghz, 100 concurrentes, 60 s)

Antes = `results/extra/go-sin-automaxprocs/` (3 reps); comprobacion = `results/extra/go-gomaxprocs/` (2 reps); despues = `results/raw/go/` (3 reps, resultados oficiales).


| Configuracion | req/s | p50 (ms) | p95 (ms) | p99 (ms) |
|---|---|---|---|---|
| Antes (sin corregir) | 11,614 | 1.52 | 70.3 | 90.4 |
| GOMAXPROCS=1 (comprobacion) | 33,223 | 1.37 | 3.5 | 43.6 |
| Despues (automaxprocs) | 34,338 | 1.24 | 3.3 | 43.6 |
