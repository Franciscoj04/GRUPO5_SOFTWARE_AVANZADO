#!/usr/bin/env python3
"""C05 / C09 - Lee results/raw y genera results/summary (CSV, tablas Markdown, graficas).

Todos los numeros salen de los archivos crudos; no se usa ningun valor externo.
Uso (desde Practica 2/):  python scripts/resumen.py
Requiere: matplotlib
"""
import csv
import json
import statistics as st
import sys
from pathlib import Path

import matplotlib

matplotlib.use("Agg")
import matplotlib.pyplot as plt  # noqa: E402

ROOT = Path(__file__).resolve().parent.parent
RAW = ROOT / "results" / "raw"
EXTRA = ROOT / "results" / "extra" / "go-gomaxprocs"
OUT = ROOT / "results" / "summary"
GRAF = OUT / "graficas"
LANGS = ["go", "rust", "dotnet", "spring"]
NOMBRE = {"go": "Go", "rust": "Rust", "dotnet": ".NET 8", "spring": "Spring Boot"}
REPS = [1, 2, 3]

# Paleta categorica validada (dataviz, modo claro): slots 1-4 en orden fijo.
COLOR = {"go": "#257de0", "rust": "#f47230", "dotnet": "#00b894", "spring": "#f2a600"}
INK, INK2, GRID, SURFACE = "#191919", "#666666", "#e6e6e6", "#ffffff"

plt.rcParams.update({
    "figure.facecolor": SURFACE, "axes.facecolor": SURFACE, "savefig.facecolor": SURFACE,
    "text.color": INK, "axes.labelcolor": INK2, "xtick.color": INK2, "ytick.color": INK2,
    "axes.edgecolor": GRID, "axes.linewidth": 1, "axes.spines.top": False,
    "axes.spines.right": False, "axes.spines.left": False,
    "axes.grid": True, "axes.axisbelow": True, "grid.color": GRID, "grid.linewidth": 1,
    "font.size": 10, "axes.titlesize": 11, "axes.titleweight": "bold", "axes.titlelocation": "left",
})


# ----------------------------------------------------------------- lectura
def lee_ghz(path):
    d = json.loads(Path(path).read_text(encoding="utf-8"))
    lat = {x["percentage"]: x["latency"] / 1e6 for x in d["latencyDistribution"]}
    ok = d["statusCodeDistribution"].get("OK", 0)
    n = d["count"]
    return {"solicitudes": n, "rps": d["rps"], "avg_ms": d["average"] / 1e6,
            "p50_ms": lat[50], "p95_ms": lat[95], "p99_ms": lat[99],
            "errores": n - ok, "tasa_errores_pct": 100.0 * (n - ok) / n if n else 0.0}


def lee_k6(path):
    m = json.loads(Path(path).read_text(encoding="utf-8"))["metrics"]
    dur = m["grpc_req_duration"]
    return {"iteraciones": m["iterations"]["count"], "rps_promedio": m["iterations"]["rate"],
            "avg_ms": dur["avg"], "p50_ms": dur["med"], "p95_ms": dur["p(95)"], "p99_ms": dur["p(99)"],
            "tasa_errores_pct": 100.0 * m["tasa_errores"].get("value", 0.0),
            "checks_fallidos": m["checks"].get("fails", 0)}


UNIT = {"b": 1 / 1048576, "kb": 1 / 1024, "kib": 1 / 1024, "mb": 0.953674, "mib": 1.0,
        "gb": 953.674, "gib": 1024.0}


def mem_mib(s):
    s = s.split("/")[0].strip().lower()
    i = len(s)
    while i and not (s[i - 1].isdigit() or s[i - 1] == "."):
        i -= 1
    return float(s[:i]) * UNIT[s[i:] or "b"]


def lee_stats(lang):
    rows = list(csv.DictReader(open(RAW / lang / "stats.csv", encoding="utf-8")))
    por_fase = {}
    for r in rows:
        por_fase.setdefault(r["fase"], []).append((float(r["cpu_perc"].rstrip("%")), mem_mib(r["mem_usage"])))
    return por_fase


def agrega(fases, nombres):
    xs = [v for n in nombres for v in fases.get(n, [])]
    cpu = [c for c, _ in xs]
    mem = [m for _, m in xs]
    return {"cpu_prom_pct": st.mean(cpu), "cpu_max_pct": max(cpu),
            "mem_prom_mib": st.mean(mem), "mem_max_mib": max(mem), "muestras": len(xs)}


# ----------------------------------------------------------------- datos
def recoge():
    ghz, k6, rec, estat = [], [], [], {}
    for l in LANGS:
        for r in REPS:
            ghz.append({"lenguaje": l, "rep": r, **lee_ghz(RAW / l / f"ghz-rep{r}.json")})
            k6.append({"lenguaje": l, "rep": r, **lee_k6(RAW / l / f"k6-rep{r}.json")})
        f = lee_stats(l)
        rec.append({"lenguaje": l, "etapa": "reposo", "rep": 0, **agrega(f, ["reposo"])})
        for esc in ("ghz", "k6"):
            for r in REPS:
                rec.append({"lenguaje": l, "etapa": esc, "rep": r, **agrega(f, [f"{esc}-rep{r}"])})
    for row in csv.DictReader(open(RAW / "imagenes.csv", encoding="utf-8")):
        estat.setdefault(row["lenguaje"], {})["imagen_mb"] = float(row["mb"])
    arr = {}
    for row in csv.DictReader(open(RAW / "arranque.csv", encoding="utf-8")):
        arr.setdefault(row["lenguaje"], []).append(float(row["ms_hasta_serving"]))
    for l, v in arr.items():
        estat[l].update({"arranque_ms_prom": st.mean(v), "arranque_ms_min": min(v), "arranque_ms_max": max(v)})
    return ghz, k6, rec, estat


def stat(rows, lang, key, **filtro):
    v = [r[key] for r in rows if r["lenguaje"] == lang and all(r[k] == x for k, x in filtro.items())]
    return st.mean(v), min(v), max(v)


def escribe_csv(path, rows):
    keys = list(rows[0])
    with open(path, "w", newline="", encoding="utf-8") as f:
        w = csv.DictWriter(f, keys)
        w.writeheader()
        for r in rows:
            w.writerow({k: (round(v, 4) if isinstance(v, float) else v) for k, v in r.items()})


# ----------------------------------------------------------------- graficas
def barras(ax, vals, fmt, titulo, unidad="", ymax=None):
    """vals: {lang: (media, min, max)}. Una barra por lenguaje, valor al extremo."""
    xs = range(len(LANGS))
    top = max(v[2] for v in vals.values())
    for i, l in enumerate(LANGS):
        m, lo, hi = vals[l]
        ax.bar(i, m, width=0.5, color=COLOR[l], zorder=3)
        if hi > lo:
            ax.plot([i, i], [lo, hi], color=INK2, lw=1.2, zorder=4)
        ax.text(i, hi + top * 0.02, fmt(m), ha="center", va="bottom", fontsize=9, color=INK, zorder=5)
    ax.set_xticks(list(xs))
    ax.set_xticklabels([NOMBRE[l] for l in LANGS], fontsize=9)
    ax.set_title(titulo)
    ax.set_ylim(0, (ymax or top) * 1.18)
    ax.grid(axis="x", visible=False)
    ax.tick_params(length=0)
    if unidad:
        ax.set_ylabel(unidad)


def leyenda(fig):
    from matplotlib.patches import Patch
    fig.legend([Patch(color=COLOR[l]) for l in LANGS], [NOMBRE[l] for l in LANGS], loc="lower center",
               ncol=4, frameon=False, bbox_to_anchor=(0.5, -0.01))


def figura(paneles, nombre, titulo, nota=None, ancho=None):
    n = len(paneles)
    fig, axs = plt.subplots(1, n, figsize=(ancho or 3.6 * n, 4.2))
    axs = [axs] if n == 1 else axs
    for ax, p in zip(axs, paneles):
        barras(ax, *p)
    fig.suptitle(titulo, x=0.01, ha="left", fontsize=12, fontweight="bold")
    if nota:
        fig.text(0.01, 0.905, nota, fontsize=8.5, color=INK2, ha="left")
    leyenda(fig)
    fig.tight_layout(rect=(0, 0.06, 1, 0.9))
    fig.savefig(GRAF / nombre, dpi=150)
    plt.close(fig)


def grafica_go_gomaxprocs():
    """Go: antes de la correccion, comprobacion con GOMAXPROCS=1 y despues (automaxprocs)."""
    antes = ROOT / "results" / "extra" / "go-sin-automaxprocs"
    if not (EXTRA.exists() and antes.exists()):
        return None
    fuentes = {
        "antes": [antes / f"ghz-rep{r}.json" for r in (1, 2, 3)],
        "env": [EXTRA / f"gomaxprocs1-rep{r}.json" for r in (1, 2)],
        "despues": [RAW / "go" / f"ghz-rep{r}.json" for r in (1, 2, 3)],
    }
    datos = {}
    for cfg, files in fuentes.items():
        v = [lee_ghz(f) for f in files]
        datos[cfg] = {k: st.mean(x[k] for x in v) for k in ("rps", "p50_ms", "p95_ms", "p99_ms")}
    fig, axs = plt.subplots(1, 4, figsize=(12, 4.4))
    cols = {"antes": "#c7dcf6", "env": "#7fb0ea", "despues": COLOR["go"]}
    etq = {"antes": "Antes", "env": "Env", "despues": "Despues"}
    for ax, (k, t, fmt) in zip(axs, [("rps", "Throughput (req/s)", lambda x: f"{x:,.0f}"),
                                      ("p50_ms", "Latencia p50 (ms)", lambda x: f"{x:.2f}"),
                                      ("p95_ms", "Latencia p95 (ms)", lambda x: f"{x:.1f}"),
                                      ("p99_ms", "Latencia p99 (ms)", lambda x: f"{x:.1f}")]):
        top = max(datos[c][k] for c in datos)
        for i, c in enumerate(datos):
            ax.bar(i, datos[c][k], width=0.55, color=cols[c], zorder=3)
            ax.text(i, datos[c][k] + top * 0.02, fmt(datos[c][k]), ha="center", va="bottom", fontsize=9)
        ax.set_xticks(range(3))
        ax.set_xticklabels([etq[c] for c in datos], fontsize=8)
        ax.set_title(t)
        ax.set_ylim(0, top * 1.18)
        ax.grid(axis="x", visible=False)
        ax.tick_params(length=0)
    fig.suptitle("Go: efecto de ajustar GOMAXPROCS al limite de 1 vCPU (ghz, 100 concurrentes, 60 s)",
                 x=0.01, ha="left", fontsize=12, fontweight="bold")
    fig.text(0.01, 0.905, "Antes = servicio sin corregir; Env = comprobacion con la variable GOMAXPROCS=1; Despues = servicio con automaxprocs (oficial)", fontsize=8.5, color=INK2)
    fig.tight_layout(rect=(0, 0, 1, 0.92))
    fig.savefig(GRAF / "go_gomaxprocs.png", dpi=150)
    plt.close(fig)
    return datos


# ----------------------------------------------------------------- principal
def md_tabla(cab, filas):
    s = "| " + " | ".join(cab) + " |\n|" + "|".join("---" for _ in cab) + "|\n"
    return s + "\n".join("| " + " | ".join(f) + " |" for f in filas) + "\n"


def main():
    for l in LANGS:
        for r in REPS:
            for f in (f"ghz-rep{r}.json", f"k6-rep{r}.json"):
                if not (RAW / l / f).exists():
                    sys.exit(f"Falta {RAW / l / f}: ejecute la bateria completa primero")
    OUT.mkdir(parents=True, exist_ok=True)
    GRAF.mkdir(parents=True, exist_ok=True)
    ghz, k6, rec, estat = recoge()
    escribe_csv(OUT / "ghz_por_repeticion.csv", ghz)
    escribe_csv(OUT / "k6_por_repeticion.csv", k6)
    escribe_csv(OUT / "recursos_por_repeticion.csv", rec)

    md = ["# Resumen de resultados (generado por scripts/resumen.py)\n",
          "Valores: media de las 3 repeticiones; entre corchetes, minimo-maximo.\n"]

    def celda(rows, l, k, f="{:.2f}", **flt):
        m, lo, hi = stat(rows, l, k, **flt)
        return f"{f.format(m)} [{f.format(lo)}-{f.format(hi)}]"

    # --- ghz
    md.append("\n## Escenario 1 - carga constante (ghz, 100 concurrentes, 60 s)\n")
    md.append(md_tabla(["Lenguaje", "req/s", "p50 (ms)", "p95 (ms)", "p99 (ms)", "Errores (%)"],
                       [[NOMBRE[l], celda(ghz, l, "rps", "{:,.0f}"), celda(ghz, l, "p50_ms"), celda(ghz, l, "p95_ms"),
                         celda(ghz, l, "p99_ms"), f"{stat(ghz, l, 'tasa_errores_pct')[0]:.3f}"] for l in LANGS]))
    # --- k6
    md.append("\n## Escenario 2 - venta flash (k6, rampa 0-500 VUs, 100 s en total)\n")
    md.append("`req/s` es el promedio de toda la prueba (incluye rampa de subida y de bajada).\n\n")
    md.append(md_tabla(["Lenguaje", "req/s prom.", "p50 (ms)", "p95 (ms)", "p99 (ms)", "Errores (%)"],
                       [[NOMBRE[l], celda(k6, l, "rps_promedio", "{:,.0f}"), celda(k6, l, "p50_ms"), celda(k6, l, "p95_ms"),
                         celda(k6, l, "p99_ms"), f"{stat(k6, l, 'tasa_errores_pct')[0]:.3f}"] for l in LANGS]))
    # --- recursos
    md.append("\n## Recursos (docker stats, ~1 muestra cada 2 s; CPU 100 % = 1 vCPU)\n")
    md.append(md_tabla(["Lenguaje", "Mem reposo (MiB)", "Mem carga ghz prom/pico (MiB)", "Mem carga k6 prom/pico (MiB)",
                        "CPU reposo (%)", "CPU ghz prom (%)", "CPU k6 prom (%)"],
                       [[NOMBRE[l],
                         f"{stat(rec, l, 'mem_prom_mib', etapa='reposo')[0]:.1f}",
                         f"{stat(rec, l, 'mem_prom_mib', etapa='ghz')[0]:.1f} / {stat(rec, l, 'mem_max_mib', etapa='ghz')[2]:.1f}",
                         f"{stat(rec, l, 'mem_prom_mib', etapa='k6')[0]:.1f} / {stat(rec, l, 'mem_max_mib', etapa='k6')[2]:.1f}",
                         f"{stat(rec, l, 'cpu_prom_pct', etapa='reposo')[0]:.1f}",
                         f"{stat(rec, l, 'cpu_prom_pct', etapa='ghz')[0]:.1f}",
                         f"{stat(rec, l, 'cpu_prom_pct', etapa='k6')[0]:.1f}"] for l in LANGS]))
    # --- estaticas
    md.append("\n## Arranque e imagen\n")
    md.append(md_tabla(["Lenguaje", "Hasta SERVING (ms)", "Tamano de imagen (MB)"],
                       [[NOMBRE[l], f"{estat[l]['arranque_ms_prom']:,.0f} [{estat[l]['arranque_ms_min']:,.0f}-{estat[l]['arranque_ms_max']:,.0f}]",
                         f"{estat[l]['imagen_mb']:.1f}"] for l in LANGS]))

    # resumen CSV consolidado
    res = []
    for l in LANGS:
        res.append({"lenguaje": l,
                    "ghz_rps": stat(ghz, l, "rps")[0], "ghz_p50_ms": stat(ghz, l, "p50_ms")[0],
                    "ghz_p95_ms": stat(ghz, l, "p95_ms")[0], "ghz_p99_ms": stat(ghz, l, "p99_ms")[0],
                    "ghz_errores_pct": stat(ghz, l, "tasa_errores_pct")[0],
                    "k6_rps_prom": stat(k6, l, "rps_promedio")[0], "k6_p50_ms": stat(k6, l, "p50_ms")[0],
                    "k6_p95_ms": stat(k6, l, "p95_ms")[0], "k6_p99_ms": stat(k6, l, "p99_ms")[0],
                    "k6_errores_pct": stat(k6, l, "tasa_errores_pct")[0],
                    "mem_reposo_mib": stat(rec, l, "mem_prom_mib", etapa="reposo")[0],
                    "mem_ghz_prom_mib": stat(rec, l, "mem_prom_mib", etapa="ghz")[0],
                    "mem_ghz_pico_mib": stat(rec, l, "mem_max_mib", etapa="ghz")[2],
                    "mem_k6_prom_mib": stat(rec, l, "mem_prom_mib", etapa="k6")[0],
                    "mem_k6_pico_mib": stat(rec, l, "mem_max_mib", etapa="k6")[2],
                    "cpu_reposo_pct": stat(rec, l, "cpu_prom_pct", etapa="reposo")[0],
                    "cpu_ghz_pct": stat(rec, l, "cpu_prom_pct", etapa="ghz")[0],
                    "cpu_k6_pct": stat(rec, l, "cpu_prom_pct", etapa="k6")[0],
                    "arranque_ms": estat[l]["arranque_ms_prom"], "imagen_mb": estat[l]["imagen_mb"]})
    escribe_csv(OUT / "resumen.csv", res)

    # --- graficas
    pct = lambda m: f"{m:.2f}"  # noqa: E731
    for esc, rows, nota in (("ghz", ghz, "ghz, 100 solicitudes concurrentes, 60 s, media de 3 repeticiones (barra de rango: min-max)"),
                            ("k6", k6, "k6, rampa de 0 a 500 VUs, media de 3 repeticiones (barra de rango: min-max)")):
        figura([({l: stat(rows, l, k) for l in LANGS}, (lambda m: f"{m:.1f}" if m >= 10 else f"{m:.2f}"), t, "ms")
                for k, t in (("p50_ms", "p50"), ("p95_ms", "p95"), ("p99_ms", "p99"))],
               f"latencia_{esc}.png", f"Latencia por percentil - {'carga constante' if esc == 'ghz' else 'venta flash'} (menor es mejor)", nota)
    figura([({l: stat(ghz, l, "rps") for l in LANGS}, lambda m: f"{m:,.0f}", "Carga constante (ghz)", "solicitudes / s"),
            ({l: stat(k6, l, "rps_promedio") for l in LANGS}, lambda m: f"{m:,.0f}", "Venta flash (k6, promedio de la prueba)", "solicitudes / s")],
           "throughput.png", "Throughput (mayor es mejor)", "Media de 3 repeticiones; tasa de errores: 0 % en las 24 corridas", ancho=9)
    figura([({l: (stat(rec, l, "mem_prom_mib", etapa="reposo")[0],) * 3 for l in LANGS}, lambda m: f"{m:.0f}", "En reposo", "MiB"),
            ({l: stat(rec, l, "mem_prom_mib", etapa="ghz") for l in LANGS}, lambda m: f"{m:.0f}", "Bajo carga constante (promedio)", "MiB"),
            ({l: stat(rec, l, "mem_max_mib", etapa="k6") for l in LANGS}, lambda m: f"{m:.0f}", "Venta flash (pico)", "MiB")],
           "memoria.png", "Memoria del contenedor (limite: 512 MiB)", "docker stats; barra de rango: min-max entre repeticiones")
    figura([({l: (stat(rec, l, "cpu_prom_pct", etapa="reposo")[0],) * 3 for l in LANGS}, lambda m: f"{m:.1f}", "En reposo", "% de 1 vCPU"),
            ({l: stat(rec, l, "cpu_prom_pct", etapa="ghz") for l in LANGS}, lambda m: f"{m:.0f}", "Bajo carga constante (promedio)", "% de 1 vCPU"),
            ({l: stat(rec, l, "cpu_prom_pct", etapa="k6") for l in LANGS}, lambda m: f"{m:.0f}", "Venta flash (promedio)", "% de 1 vCPU")],
           "cpu.png", "CPU del contenedor (limite: 1 vCPU = 100 %)", "docker stats; barra de rango: min-max entre repeticiones")
    figura([({l: (estat[l]["arranque_ms_prom"] / 1000, estat[l]["arranque_ms_min"] / 1000, estat[l]["arranque_ms_max"] / 1000) for l in LANGS},
             lambda m: f"{m:.2f}", "Hasta health check SERVING", "segundos")],
           "arranque.png", "Tiempo de arranque (menor es mejor)",
           "Incluye creacion del contenedor y el costo de docker exec (igual en los 4); 3 repeticiones", ancho=5.2)
    figura([({l: (estat[l]["imagen_mb"],) * 3 for l in LANGS}, lambda m: f"{m:.0f}", "Tamano final de la imagen", "MB")],
           "imagen.png", "Tamano de imagen (menor es mejor)", None, ancho=5.2)
    go = grafica_go_gomaxprocs()

    if go:
        md.append("\n## Go: antes y despues de la correccion de GOMAXPROCS (ghz, 100 concurrentes, 60 s)\n")
        md.append("Antes = `results/extra/go-sin-automaxprocs/` (3 reps); comprobacion = `results/extra/go-gomaxprocs/` "
                  "(2 reps); despues = `results/raw/go/` (3 reps, resultados oficiales).\n\n")
        nom = {"antes": "Antes (sin corregir)", "env": "GOMAXPROCS=1 (comprobacion)", "despues": "Despues (automaxprocs)"}
        md.append(md_tabla(["Configuracion", "req/s", "p50 (ms)", "p95 (ms)", "p99 (ms)"],
                           [[nom[c], f"{go[c]['rps']:,.0f}", f"{go[c]['p50_ms']:.2f}", f"{go[c]['p95_ms']:.1f}",
                             f"{go[c]['p99_ms']:.1f}"] for c in go]))
    (OUT / "tablas.md").write_text("\n".join(md), encoding="utf-8")
    print("Resumen escrito en", OUT)


if __name__ == "__main__":
    main()
