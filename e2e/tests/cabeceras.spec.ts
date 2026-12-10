// Toda respuesta, también las de error, sale con las cabeceras de seguridad.
import { expect, test } from "@playwright/test";

const rutas = [
  { nombre: "200", metodo: "GET", ruta: "/healthz" },
  { nombre: "404", metodo: "GET", ruta: "/no-existe" },
  { nombre: "404 dentro de /v1", metodo: "GET", ruta: "/v1/no-existe" },
  { nombre: "405", metodo: "DELETE", ruta: "/healthz" },
];

for (const { nombre, metodo, ruta } of rutas) {
  test(`cabeceras de seguridad en una respuesta ${nombre}`, async ({ request }) => {
    const res = await request.fetch(ruta, { method: metodo });
    const h = res.headers();
    expect(h["content-security-policy"]).toBe("default-src 'none'; frame-ancestors 'none'; base-uri 'none'");
    expect(h["x-content-type-options"]).toBe("nosniff");
    expect(h["x-frame-options"]).toBe("DENY");
    expect(h["referrer-policy"]).toBe("no-referrer");
    expect(h["cross-origin-opener-policy"]).toBe("same-origin");
    expect(h["cross-origin-resource-policy"]).toBe("same-site");
    expect(h["cache-control"]).toBe("no-store");
    // compose.e2e.yml corre en modo prod con URL pública https: HSTS obligatorio.
    expect(h["strict-transport-security"]).toBe("max-age=63072000; includeSubDomains; preload");
  });
}

test("ataque: huella del servidor — no hay Server ni X-Powered-By", async ({ request }) => {
  const res = await request.get("/no-existe");
  expect(res.headers()["content-type"]).toBe("application/problem+json");
  expect(res.headers()["server"]).toBeUndefined();
  expect(res.headers()["x-powered-by"]).toBeUndefined();
});
