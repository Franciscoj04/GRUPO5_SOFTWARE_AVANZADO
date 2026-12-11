import { createServer } from "node:http";
function json(response, status, body) {
    response.writeHead(status, {
        "content-type": "application/json; charset=utf-8",
        "cache-control": "no-store",
    });
    response.end(JSON.stringify(body));
}
export function createHttpServer(reportes) {
    return createServer(async (request, response) => {
        try {
            const url = new URL(request.url || "/", `http://${request.headers.host || "localhost"}`);
            if (request.method === "GET" && url.pathname === "/healthz") {
                json(response, 200, { status: "ok" });
                return;
            }
            if (request.method === "GET" && url.pathname === "/api/reportes/eventos-por-fecha") {
                const fecha = url.searchParams.get("fecha") || undefined;
                const reporte = await reportes.resumen(fecha);
                json(response, 200, reporte);
                return;
            }
            json(response, 404, { error: "ruta no encontrada" });
        }
        catch (error) {
            const message = error instanceof Error ? error.message : "error desconocido";
            if (message.startsWith("fecha debe")) {
                json(response, 400, { error: message });
                return;
            }
            console.error("No se pudo generar el reporte", error);
            json(response, 502, { error: "no se pudo consultar el Catalogo" });
        }
    });
}
