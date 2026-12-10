// Antes de correr nada, confirmar que el objetivo es Hexal Manager.
//
// Las pruebas de seguridad suelen afirmar que algo NO está (una cabecera, un
// dato filtrado). Contra otro servicio que escucha en el mismo puerto pasarían
// todas sin probar nada. Esto pasó de verdad el 10-dic-2026: en el 8090 había
// otra API.
import { request } from "@playwright/test";

import { URL_API } from "./playwright.config.js";

export default async function verificarObjetivo(): Promise<void> {
  const ctx = await request.newContext({ baseURL: URL_API });
  try {
    const res = await ctx.get("/healthz").catch((e: Error) => {
      throw new Error(`No hay nada escuchando en ${URL_API}. ¿Corriste 'make e2e'?\n${e.message}`);
    });
    const cuerpo = await res.json().catch(() => null);
    const pareceHexal =
      res.status() === 200 &&
      cuerpo?.estado === "ok" &&
      /^[0-9a-f]{32}$/.test(res.headers()["x-request-id"] ?? "") &&
      res.headers()["content-security-policy"]?.startsWith("default-src 'none'");
    if (!pareceHexal) {
      throw new Error(`Lo que responde en ${URL_API} no es la API de Hexal Manager: se aborta para no dar falsos verdes.`);
    }
  } finally {
    await ctx.dispose();
  }
}
