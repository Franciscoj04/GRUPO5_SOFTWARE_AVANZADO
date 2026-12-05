import assert from "node:assert/strict";
import test from "node:test";
import { resumirEventosPorFecha, validarFecha } from "../src/reportes-service.js";

test("resume eventos activos y cancelados por fecha", () => {
  const reporte = resumirEventosPorFecha([
    { id: "1", nombre: "Jazz", fecha: "2026-12-12", estado: 1 },
    { id: "2", nombre: "Cloud", fecha: "2026-12-12", estado: 2 },
    { id: "3", nombre: "Sinfónica", fecha: "2026-12-20", estado: 1 },
  ]);

  assert.deepEqual(reporte, {
    fechaSolicitada: null,
    totalEventos: 3,
    resumenes: [
      { fecha: "2026-12-12", total: 2, activos: 1, cancelados: 1 },
      { fecha: "2026-12-20", total: 1, activos: 1, cancelados: 0 },
    ],
  });
});

test("filtra una fecha y conserva cero cuando no hay eventos", () => {
  const reporte = resumirEventosPorFecha(
    [{ id: "1", nombre: "Jazz", fecha: "2026-12-12", estado: 1 }],
    "2026-12-13",
  );
  assert.deepEqual(reporte.resumenes, [
    { fecha: "2026-12-13", total: 0, activos: 0, cancelados: 0 },
  ]);
  assert.equal(reporte.totalEventos, 0);
});

test("valida fechas calendario en formato ISO", () => {
  assert.equal(validarFecha("2026-12-12"), true);
  assert.equal(validarFecha("2026-02-30"), false);
  assert.equal(validarFecha("12-12-2026"), false);
});
