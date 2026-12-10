// Petición HTTP/1.1 escrita byte a byte sobre TCP, para los ataques de
// protocolo que los clientes HTTP normales se niegan a enviar.
import { connect } from "node:net";

import { URL_API } from "../playwright.config.js";

export interface RespuestaCruda {
  /** Estado de la primera respuesta. */
  estado: number;
  /** Estados de todas las respuestas que llegaron por la conexión. */
  estados: number[];
  crudo: string;
}

export function peticionCruda(bytes: string, plazoMs = 5000): Promise<RespuestaCruda> {
  const { hostname, port } = new URL(URL_API);
  return new Promise((resolver, rechazar) => {
    const socket = connect({ host: hostname, port: Number(port) }, () => socket.end(bytes));
    let crudo = "";
    socket.setEncoding("latin1");
    socket.setTimeout(plazoMs, () => socket.destroy(new Error("el servidor no respondió a tiempo")));
    socket.on("data", (d: string) => (crudo += d));
    socket.on("error", rechazar);
    socket.on("close", () => {
      const m = /^HTTP\/1\.[01] (\d{3})/.exec(crudo);
      if (!m) return rechazar(new Error(`respuesta no HTTP: ${JSON.stringify(crudo.slice(0, 200))}`));
      const estados = [...crudo.matchAll(/HTTP\/1\.[01] (\d{3})/g)].map((x) => Number(x[1]));
      resolver({ estado: Number(m[1]), estados, crudo });
    });
  });
}
