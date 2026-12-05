import { createHttpServer } from "./http-server.js";
import { CatalogoClient } from "./catalogo-client.js";
import { loadConfig, type ReportesConfig } from "./config.js";
import { ReportesService } from "./reportes-service.js";
import { TokenCache } from "./token-cache.js";

let config: ReportesConfig;
try {
  config = loadConfig();
} catch (error) {
  console.error(error instanceof Error ? error.message : error);
  process.exit(1);
}

const tokens = new TokenCache(
  config.tokenUrl,
  config.clientId,
  config.clientSecret,
  config.tokenSkewSeconds,
);
const catalogo = new CatalogoClient({
  address: config.catalogoAddress,
  protoPath: config.protoPath,
  deadlineMs: config.catalogoDeadlineMs,
});
const reportes = new ReportesService(tokens, catalogo);
const server = createHttpServer(reportes);

server.listen(config.httpPort, "0.0.0.0", () => {
  console.info("Servicio de Reportes escuchando", {
    puerto: config.httpPort,
    catalogo: config.catalogoAddress,
    tokenUrl: config.tokenUrl,
    clientId: config.clientId,
  });
});

function shutdown(signal: string): void {
  console.info(`Recibido ${signal}; apagando Reportes`);
  catalogo.close();
  server.close(() => process.exit(0));
}

process.once("SIGINT", () => shutdown("SIGINT"));
process.once("SIGTERM", () => shutdown("SIGTERM"));
