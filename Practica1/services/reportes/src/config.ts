export interface ReportesConfig {
  httpPort: number;
  tokenUrl: string;
  clientId: string;
  clientSecret: string;
  catalogoAddress: string;
  protoPath: string;
  tokenSkewSeconds: number;
  catalogoDeadlineMs: number;
}

function required(name: string): string {
  const value = process.env[name]?.trim();
  if (!value) {
    throw new Error(`falta la variable de entorno ${name}`);
  }
  return value;
}

function positiveInteger(name: string, fallback: number): number {
  const raw = process.env[name];
  if (!raw) return fallback;
  const value = Number(raw);
  if (!Number.isInteger(value) || value <= 0) {
    throw new Error(`${name} debe ser un entero positivo`);
  }
  return value;
}

export function loadConfig(): ReportesConfig {
  return {
    httpPort: positiveInteger("REPORTES_HTTP_PORT", 8081),
    tokenUrl: required("OIDC_TOKEN_URL"),
    clientId: process.env.REPORTES_CLIENT_ID?.trim() || "reportes-service",
    clientSecret: required("REPORTES_CLIENT_SECRET"),
    catalogoAddress: process.env.CATALOGO_GRPC_ADDR?.trim() || "catalogo:50051",
    protoPath: process.env.REPORTES_PROTO_PATH?.trim() || "/app/proto/catalogo.proto",
    tokenSkewSeconds: positiveInteger("REPORTES_TOKEN_SKEW_SECONDS", 30),
    catalogoDeadlineMs: positiveInteger("CATALOGO_GRPC_DEADLINE_MS", 5000),
  };
}
