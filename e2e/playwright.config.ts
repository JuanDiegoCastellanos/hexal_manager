// Pruebas E2E de caja negra.
//
// Apuntan a la imagen Docker de producción levantada con compose.e2e.yml
// (`make e2e`). No importan nada del código Go: hablan HTTP como cualquier
// cliente de internet. Por ahora solo hay proyecto `api` (sin navegador);
// el frontend de la fase 5 sumará proyectos con Chromium/WebKit.
import { defineConfig } from "@playwright/test";

export const URL_API = process.env.HEXAL_E2E_URL ?? "http://127.0.0.1:8095";
// Origen de la web permitido por CORS en compose.e2e.yml.
export const ORIGEN_WEB = "https://app.hexal.test";

export default defineConfig({
  testDir: "./tests",
  globalSetup: "./verificar-objetivo.ts",
  fullyParallel: true,
  forbidOnly: !!process.env.CI,
  retries: 0, // una prueba de seguridad intermitente es un bug, no se reintenta
  reporter: process.env.CI ? [["list"], ["html", { open: "never" }]] : "list",
  use: { baseURL: URL_API },
  projects: [{ name: "api" }],
});
