import { expect, test } from "@playwright/test";

test.describe("salud", () => {
  test("/healthz responde 200 en JSON", async ({ request }) => {
    const res = await request.get("/healthz");
    expect(res.status()).toBe(200);
    expect(res.headers()["content-type"]).toContain("application/json");
    expect((await res.json()).estado).toBe("ok");
  });

  test("/readyz confirma que Postgres y Valkey responden", async ({ request }) => {
    const res = await request.get("/readyz");
    expect(res.status()).toBe(200);
    const cuerpo = await res.json();
    expect(cuerpo.estado).toBe("ok");
    expect(cuerpo.dependencias).toEqual({ postgres: "ok", valkey: "ok" });
  });
});
