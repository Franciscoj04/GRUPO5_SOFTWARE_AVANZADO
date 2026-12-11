export class TokenCache {
    tokenUrl;
    clientId;
    clientSecret;
    skewSeconds;
    fetchImpl;
    cached;
    requestInFlight;
    constructor(tokenUrl, clientId, clientSecret, skewSeconds = 30, fetchImpl = fetch) {
        this.tokenUrl = tokenUrl;
        this.clientId = clientId;
        this.clientSecret = clientSecret;
        this.skewSeconds = skewSeconds;
        this.fetchImpl = fetchImpl;
    }
    async getToken(forceRefresh = false) {
        if (!forceRefresh && this.cached && Date.now() < this.cached.refreshAt) {
            console.info("Reutilizando access_token desde cache", {
                venceEnSegundos: Math.max(0, Math.floor((this.cached.expiresAt - Date.now()) / 1000)),
            });
            return this.cached.accessToken;
        }
        // Evita pedir varios tokens si llegan solicitudes concurrentes cuando la
        // entrada de cache acaba de vencer.
        if (this.requestInFlight)
            return this.requestInFlight;
        this.requestInFlight = this.fetchToken();
        try {
            return await this.requestInFlight;
        }
        finally {
            this.requestInFlight = undefined;
        }
    }
    invalidate(token) {
        if (!this.cached || !token || this.cached.accessToken === token) {
            this.cached = undefined;
            console.info("Cache de access_token invalidada");
        }
    }
    async fetchToken() {
        const basic = Buffer.from(`${this.clientId}:${this.clientSecret}`, "utf8").toString("base64");
        const body = new URLSearchParams({ grant_type: "client_credentials" });
        const response = await this.fetchImpl(this.tokenUrl, {
            method: "POST",
            headers: {
                accept: "application/json",
                authorization: `Basic ${basic}`,
                "content-type": "application/x-www-form-urlencoded",
            },
            body,
        });
        const raw = await response.text();
        let payload;
        try {
            payload = JSON.parse(raw);
        }
        catch {
            throw new Error(`Keycloak devolvio una respuesta no JSON (HTTP ${response.status})`);
        }
        if (!response.ok) {
            const detail = payload.error_description || payload.error || `HTTP ${response.status}`;
            throw new Error(`no se pudo obtener el token: ${detail}`);
        }
        if (!payload.access_token || !Number.isFinite(payload.expires_in)) {
            throw new Error("la respuesta de Keycloak no contiene access_token/expires_in");
        }
        const expiresAt = Date.now() + Number(payload.expires_in) * 1000;
        const refreshAt = expiresAt - this.skewSeconds * 1000;
        this.cached = {
            accessToken: payload.access_token,
            refreshAt,
            expiresAt,
        };
        console.info("Nuevo access_token obtenido con Client Credentials", {
            clientId: this.clientId,
            expiresInSeconds: payload.expires_in,
            renuevaAntesDeSegundos: this.skewSeconds,
        });
        return payload.access_token;
    }
}
