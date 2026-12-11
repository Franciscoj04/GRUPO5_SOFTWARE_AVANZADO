function required(name) {
    const value = process.env[name]?.trim();
    if (!value) {
        throw new Error(`falta la variable de entorno ${name}`);
    }
    return value;
}
function positiveInteger(name, fallback) {
    const raw = process.env[name];
    if (!raw)
        return fallback;
    const value = Number(raw);
    if (!Number.isInteger(value) || value <= 0) {
        throw new Error(`${name} debe ser un entero positivo`);
    }
    return value;
}
export function loadConfig() {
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
