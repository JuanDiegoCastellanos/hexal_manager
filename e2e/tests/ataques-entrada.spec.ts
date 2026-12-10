// Entradas hostiles contra el borde HTTP: lo que un atacante prueba primero.
import { expect, test } from "@playwright/test";

import { ORIGEN_WEB } from "../playwright.config.js";
import { peticionCruda } from "./crudo.js";

const HEX32 = /^[0-9a-f]{32}$/;

test.describe("errores", () => {
  test("404 usa problem+json (RFC 9457) con requestId", async ({ request }) => {
    const res = await request.get("/no-existe");
    expect(res.status()).toBe(404);
    expect(res.headers()["content-type"]).toBe("application/problem+json");
    const p = await res.json();
    expect(p).toMatchObject({
      type: "https://manager.hexalsoft.com/errores/no-encontrado",
      status: 404,
      instance: "/no-existe",
    });
    expect(p.requestId).toBe(res.headers()["x-request-id"]);
  });

  test("405 con método no permitido", async ({ request }) => {
    const res = await request.delete("/healthz");
    expect(res.status()).toBe(405);
    expect((await res.json()).type).toBe("https://manager.hexalsoft.com/errores/metodo-no-permitido");
  });

  test("ataque: TRACE no devuelve la petición (Cross-Site Tracing)", async ({ request }) => {
    const res = await request.fetch("/healthz", {
      method: "TRACE",
      headers: { Cookie: "sesion=secreta" },
    });
    expect(res.status()).toBe(405);
    expect(await res.text()).not.toContain("secreta");
  });

  test("ataque: los errores no revelan tecnología interna", async ({ request }) => {
    for (const ruta of ["/no-existe", "/v1/no-existe", "/%00", "/v1/%2e%2e/%2e%2e/etc/passwd"]) {
      const res = await request.get(ruta);
      expect(res.headers()["content-type"], ruta).toBe("application/problem+json");
      const texto = (await res.text()).toLowerCase();
      for (const pista of ["goroutine", "panic", "pgx", "chi", "runtime", "sql", "/src/"]) {
        expect(texto, `${ruta} menciona "${pista}"`).not.toContain(pista);
      }
    }
  });
});

test.describe("X-Request-ID", () => {
  test("se acepta un id con forma sana (trazabilidad desde el proxy)", async ({ request }) => {
    const res = await request.get("/healthz", { headers: { "X-Request-ID": "cf-ray-12345678" } });
    expect(res.headers()["x-request-id"]).toBe("cf-ray-12345678");
  });

  const hostiles = {
    "inyección en logs": 'x"},{"nivel":"ERROR","msg":"falso',
    "HTML": "<script>alert(1)</script>",
    "demasiado largo": "a".repeat(200),
    "demasiado corto": "abc",
  };
  for (const [nombre, valor] of Object.entries(hostiles)) {
    test(`ataque: X-Request-ID hostil (${nombre}) se reemplaza`, async ({ request }) => {
      const res = await request.get("/healthz", { headers: { "X-Request-ID": valor } });
      expect(res.headers()["x-request-id"]).toMatch(HEX32);
    });
  }
});

test.describe("CORS", () => {
  test("el origen de la web recibe CORS con credenciales", async ({ request }) => {
    const res = await request.get("/healthz", { headers: { Origin: ORIGEN_WEB } });
    expect(res.headers()["access-control-allow-origin"]).toBe(ORIGEN_WEB);
    expect(res.headers()["access-control-allow-credentials"]).toBe("true");
    expect(res.headers()["vary"]).toContain("Origin");
  });

  const origenesHostiles = [
    "https://evil.example",
    "null", // iframes con sandbox y file://
    `${ORIGEN_WEB}.evil.example`, // sufijo
    "http://app.hexal.test", // mismo host sin TLS
  ];
  for (const origen of origenesHostiles) {
    test(`ataque: origen no permitido ${origen} no recibe CORS`, async ({ request }) => {
      const res = await request.get("/healthz", { headers: { Origin: origen } });
      expect(res.status()).toBe(200);
      expect(res.headers()["access-control-allow-origin"]).toBeUndefined();
      expect(res.headers()["access-control-allow-credentials"]).toBeUndefined();
    });

    test(`ataque: preflight desde ${origen} no habilita métodos`, async ({ request }) => {
      const res = await request.fetch("/v1/cualquier-cosa", {
        method: "OPTIONS",
        headers: { Origin: origen, "Access-Control-Request-Method": "DELETE" },
      });
      expect(res.headers()["access-control-allow-origin"]).toBeUndefined();
      expect(res.headers()["access-control-allow-methods"]).toBeUndefined();
    });
  }
});

test.describe("tamaño y forma de la petición", () => {
  // Con y sin rutas: el límite es global (ver TestLimiteDeCuerpoAplicaAunqueNoHayaRutas).
  test("ataque: cuerpo de 2 MB → 413 sin leerlo entero", async ({ request }) => {
    const res = await request.post("/v1/cualquier-cosa", {
      headers: { "Content-Type": "application/json" },
      data: "x".repeat(2 << 20),
    });
    expect(res.status()).toBe(413);
    expect((await res.json()).type).toBe("https://manager.hexalsoft.com/errores/cuerpo-demasiado-grande");
  });

  test("ataque: cabeceras de 80 KB → 431", async ({ request }) => {
    const res = await request.get("/healthz", { headers: { "X-Relleno": "a".repeat(80 << 10) } });
    expect(res.status()).toBe(431);
  });
});

// Estos ataques necesitan bytes que ningún cliente HTTP decente deja enviar:
// van por un socket crudo.
test.describe("protocolo", () => {
  test("ataque: CRLF en una cabecera (inyección / response splitting) → 400", async () => {
    const r = await peticionCruda(
      "GET /healthz HTTP/1.1\r\nHost: x\r\nX-Request-ID: abcdefgh\r\nX-Inyectada: 1\rSet-Cookie: a=b\r\nConnection: close\r\n\r\n",
    );
    expect(r.estado).toBe(400);
    expect(r.crudo).not.toMatch(/set-cookie/i);
  });

  // RFC 9112 §6.3: con Content-Length y Transfer-Encoding a la vez manda TE.
  // Go, Caddy y Cloudflare hacen lo mismo, así que proxy y API cortan la
  // petición en el mismo byte: no hay desincronización. Si la API usara
  // Content-Length, "GET /escondida" quedaría dentro del cuerpo y aquí
  // llegaría una sola respuesta.
  test("ataque: request smuggling CL.TE — la API corta donde dice Transfer-Encoding", async () => {
    const r = await peticionCruda(
      "POST /healthz HTTP/1.1\r\nHost: x\r\nContent-Length: 40\r\nTransfer-Encoding: chunked\r\n\r\n" +
        "0\r\n\r\nGET /escondida HTTP/1.1\r\nHost: x\r\nConnection: close\r\n\r\n",
    );
    expect(r.estados).toEqual([405, 404]);
  });

  const teHostiles = {
    "ofuscado (xchunked)": ["Transfer-Encoding: xchunked", 501],
    "doble (chunked + identity)": ["Transfer-Encoding: chunked\r\nTransfer-Encoding: identity", 501],
    "con espacio antes de los dos puntos": ["Transfer-Encoding : chunked", 400],
  } as const;
  for (const [nombre, [cabecera, estado]] of Object.entries(teHostiles)) {
    test(`ataque: Transfer-Encoding ${nombre} → ${estado}`, async () => {
      const r = await peticionCruda(
        `POST /healthz HTTP/1.1\r\nHost: x\r\n${cabecera}\r\nConnection: close\r\n\r\n0\r\n\r\n`,
      );
      expect(r.estados).toEqual([estado]);
    });
  }

  test("ataque: petición HTTP/1.1 sin Host → 400", async () => {
    const r = await peticionCruda("GET /healthz HTTP/1.1\r\nConnection: close\r\n\r\n");
    expect(r.estado).toBe(400);
  });

  test("ataque: dos Content-Length distintos → 400", async () => {
    const r = await peticionCruda(
      "POST /healthz HTTP/1.1\r\nHost: x\r\nContent-Length: 1\r\nContent-Length: 2\r\nConnection: close\r\n\r\nab",
    );
    expect(r.estado).toBe(400);
  });
});
