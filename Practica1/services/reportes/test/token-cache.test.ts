import assert from "node:assert/strict";
import test from "node:test";
import { TokenCache, type FetchLike } from "../src/token-cache.js";

test("reutiliza el token hasta la ventana de renovacion", async () => {
  let requests = 0;
  const fetchMock: FetchLike = async () => {
    requests += 1;
    return new Response(JSON.stringify({ access_token: `token-${requests}`, expires_in: 300 }), {
      status: 200,
      headers: { "content-type": "application/json" },
    });
  };
  const cache = new TokenCache("http://keycloak/token", "reportes-service", "secret", 30, fetchMock);

  assert.equal(await cache.getToken(), "token-1");
  assert.equal(await cache.getToken(), "token-1");
  assert.equal(requests, 1);

  cache.invalidate("token-1");
  assert.equal(await cache.getToken(), "token-2");
  assert.equal(requests, 2);
});

test("unifica solicitudes concurrentes de token", async () => {
  let requests = 0;
  const fetchMock: FetchLike = async () => {
    requests += 1;
    await new Promise((resolve) => setTimeout(resolve, 5));
    return new Response(JSON.stringify({ access_token: "token-unico", expires_in: 300 }), { status: 200 });
  };
  const cache = new TokenCache("http://keycloak/token", "reportes-service", "secret", 30, fetchMock);
  const tokens = await Promise.all([cache.getToken(), cache.getToken(), cache.getToken()]);

  assert.deepEqual(tokens, ["token-unico", "token-unico", "token-unico"]);
  assert.equal(requests, 1);
});
