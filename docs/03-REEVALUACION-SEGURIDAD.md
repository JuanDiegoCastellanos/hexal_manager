# Reevaluación de la fase 0 y plan de blindaje

> 10-dic-2026. Revisión del código de la fase 0 hecha **como si fuera un atacante**, antes de arrancar la fase 1.
> La pauta: una protección solo existe si una prueba automática la demuestra y falla el día que alguien la rompa.

## 1. Cómo trabajamos desde ahora (obligatorio)

1. **TDD estricto.** Cada cambio empieza por una prueba que falla (🔴), sigue con el código mínimo que la pone en verde (🟢) y termina con un refactor sin cambiar el comportamiento (🔵).
2. **Un punto a la vez.** Para cada punto se muestra:
   - la prueba en rojo, con su salida real;
   - el código que la pone en verde;
   - un análisis de lo que se escribió;
   - el resultado de `make test`, `make lint` y `make e2e`.

   Solo después se pasa al siguiente punto.
3. **Tres niveles de prueba:**
   - **Unitarias Go** (`go test`): la lógica de cada pieza.
   - **Integración Go:** contra Postgres y Valkey reales, nunca con mocks de la base.
   - **E2E con Playwright** (`e2e/`): caja negra contra **la imagen Docker de producción**, levantada con su compose. Ataca la API desde fuera, igual que lo haría alguien en internet. Cuando llegue el frontend (fase 5), la misma suite prueba el navegador.
4. **Cada vector de ataque tiene su prueba con nombre propio** (`ataque: …`). Así, si alguien rompe una protección, la falla se lee sola en el CI.

## 2. Hallazgos en el código actual

Severidad: 🔴 alta · 🟠 media · 🟡 baja.

| # | Sev. | Dónde | Hallazgo | Ataque que habilita |
|---|---|---|---|---|
| H1 | 🔴 | `cmd/api/main.go` | La API migra al arrancar, así que **el proceso de larga vida tiene la contraseña del dueño del esquema** (`DATABASE_URL_MIGRACIONES`). | Con una ejecución remota de código o una lectura de variables de entorno (`/proc/self/environ`, `docker inspect`), el atacante obtiene el rol dueño. Desde ahí puede desactivar RLS, borrar tablas o leer todo. Esto anula el modelo de dos roles del ADR 0002. |
| H2 | 🔴 | `web/` | **No hay protección CSRF.** Las sesiones van a ir en cookies (fase 1). | Otra web hace que el navegador del administrador envíe un `POST` con su cookie. |
| H3 | 🔴 | `web/` | **No hay límite de peticiones** (rate limit). | Fuerza bruta, relleno de credenciales (credential stuffing), scraping y agotamiento del pool de la base. |
| H4 | 🟠 | `web.Leer` | No exige `Content-Type: application/json`. | CSRF con `<form enctype="text/plain">`, que el navegador manda sin preflight, y confusión de tipos. |
| H5 | 🟠 | `web.Fallar` | En 409 y 400 devuelve `err.Error()` al cliente. Un error envuelto desde la capa de datos (pgx) llegaría tal cual. | Filtración de nombres de tablas, restricciones o SQL. |
| H6 | 🟠 | `web.Fallar` | Cuando vence el plazo de la petición (`context.DeadlineExceeded`) responde **500** y lo registra como error. Si el cliente cancela, también responde 500. | Ruido en las alertas: un atacante que corta conexiones llena Sentry. Además, el código HTTP es incorrecto: debería ser 503. |
| H7 | 🟠 | `web/salud.go` | `/readyz` es público y en **cada** llamada hace ping a Postgres y Valkey. | Amplificación: cada petición barata genera dos llamadas a la infraestructura. |
| H8 | 🟡 | `/healthz`, `/readyz` | Exponen la versión exacta y el nombre de las dependencias. | Reconocimiento: el atacante sabe qué CVE probar. |
| H9 | 🟡 | `web.Leer` | `encoding/json` acepta **claves duplicadas** (gana la última) y no tiene un tope de profundidad razonable. | Diferencias de interpretación entre parsers (un validador ve un valor y Go ve otro). Consumo de CPU con JSON muy anidado. |
| H10 | 🟡 | `config` | Las contraseñas solo llegan por variables de entorno. | Quedan visibles en `docker inspect` y en volcados de errores. Se recomienda soportar `*_FILE` (Docker secrets). |
| H11 | 🟡 | `Dockerfile`, compose | Las imágenes base van por tag, no por digest. | Si alguien reemplaza el tag en el registro, se cuela una imagen manipulada (cadena de suministro). |
| H12 | 🟡 | CI | No hay SBOM, ni firma de la imagen, ni escaneo dinámico (DAST), ni fuzzing. | Sin cada uno de estos queda un punto ciego. |
| H13 | 🟠 | `web/router.go` | *(Lo encontró P1)* chi **se salta los middlewares de un subrouter sin rutas**: el límite de cuerpo de `/v1` no aplicaba. | Una protección que depende de que existan rutas. **Corregido en P1**: el límite ahora es global. |
| H14 | 🟡 | Suite E2E | *(Lo encontró P1)* En el 8090 respondía otra API y 6 pruebas negativas pasaban contra ella. | Falsos verdes. **Corregido en P1**: puerto 8095, `globalSetup` que verifica que el objetivo sea Hexal y una afirmación positiva en cada prueba negativa. |

### Lo que ya está bien (y quedará cubierto por pruebas E2E)

- Las cabeceras de seguridad, con una CSP cerrada.
- Los errores sin detalles internos en los 500.
- `X-Request-ID` validado, para que no se pueda inyectar texto en los logs.
- La IP del cliente no se puede falsificar sin un proxy de confianza.
- CORS con lista blanca y sin `*`.
- Límite de tamaño del cuerpo y lectura estricta del JSON.
- Timeouts contra Slowloris (`ReadHeaderTimeout`) y `MaxHeaderBytes`.
- Rol de la app sin privilegios, verificado con una prueba.
- Imagen distroless que corre como `nonroot`.
- Actions fijadas por SHA, `persist-credentials: false` y `permissions: contents: read`.

## 3. Puntos de trabajo (en orden)

Cada punto termina con todo en verde y un commit propio.

| Punto | Qué | Cierra | Prueba que lo demuestra |
|---|---|---|---|
| **P1** ✅ | Arnés **Playwright** E2E contra la imagen real: compose de pruebas, `make e2e` y job en el CI. Primero pruebas de caracterización de lo que ya funciona. | Base de todo lo demás, H13 y H14 | `e2e/tests/*.spec.ts`: 34 pruebas |
| **P2** | `api migrar` como comando aparte, que se ejecuta una vez y termina. La API ya no recibe ni acepta la URL del dueño. | H1 | Go: config rechaza la URL del dueño en modo servidor. E2E: el contenedor de la API no tiene la variable. |
| **P3** | Errores seguros: mensaje público explícito, nunca `err.Error()`. Plazo vencido → 503 y cliente cancelado → 499 sin ruido. | H5, H6 | Go: tabla de errores envueltos que no deben filtrarse. |
| **P4** | CSRF con `http.CrossOriginProtection` (Go 1.25+), más `Content-Type` obligatorio → 415. | H2, H4 | E2E `ataque: CSRF desde otro origen`, `ataque: form text/plain`. |
| **P5** | Rate limit por IP en Valkey (GCRA), con 429 y `Retry-After`. Si Valkey cae, el límite pasa a memoria local (decisión documentada). | H3 | Go con Valkey real. E2E `ataque: ráfaga de 200 peticiones`. |
| **P6** | Salud: `/healthz` sin versión. `/readyz` con caché de 1 s y sin detalles hacia fuera; la versión queda solo en logs y trazas. | H7, H8 | E2E `ataque: reconocimiento por /readyz`. |
| **P7** | JSON endurecido: rechazar claves duplicadas y limitar la profundidad. | H9 | Go: tabla de cargas maliciosas y fuzzing (`go test -fuzz`). |
| **P8** | Secretos `*_FILE` (Docker secrets). | H10 | Go: config lee el archivo, falla si los permisos están abiertos y nunca imprime el valor. |
| **P9** | Cadena de suministro: imágenes por digest, `go mod verify`, SBOM (syft), firma con **cosign** keyless y procedencia SLSA. Trivy también revisa Dockerfile y compose. | H11, H12 | CI: `cosign verify` sobre la imagen publicada. |
| **P10** | DAST: **OWASP ZAP** en modo API scan en el CI, contra el contenedor y usando `openapi.yaml`. Fuzzing Go en `Leer`, `requestID`, `ipCliente` y config. | H12 | CI: ZAP sin alertas medias o altas. |

Después de P10 arranca la **fase 1** (identidad y tenant), y sus protecciones también salen de pruebas escritas primero.

## 4. Cobertura frente a OWASP API Security Top 10 (2023)

| Riesgo | Dónde se cierra | Prueba |
|---|---|---|
| API1 Autorización a nivel de objeto (BOLA/IDOR) | Fase 1: RLS + UUIDv7 + `x-permiso` | E2E con **dos conjuntos**: el usuario de A pide recursos de B y recibe 404. Go: RLS sin `SET app.copropiedad` devuelve 0 filas. |
| API2 Autenticación rota | Fase 1: Argon2id, sesiones opacas revocables, TOTP, bloqueo progresivo | E2E: fuerza bruta → 429, enumeración de usuarios (misma respuesta y mismo tiempo), fijación de sesión, cookie `__Host-` + `HttpOnly` + `SameSite`. |
| API3 Autorización a nivel de propiedad (mass assignment) | `Leer` estricto (ya existe) + DTOs generados | E2E: enviar `"rol":"superadmin"` → 400. |
| API4 Consumo de recursos sin límite | P5 + tope de cuerpo y timeouts (ya) + paginación obligatoria (fase 1) | E2E: ráfaga, cuerpo de 2 MB, `?limite=100000`. |
| API5 Autorización a nivel de función | Fase 1: `x-permiso` obligatorio por operación; el CI falla si falta | Go: prueba que recorre el router y exige permiso en cada ruta. E2E: residente → endpoint de admin = 403. |
| API6 Flujos de negocio sensibles | Fase 3: idempotencia en pagos, límites por usuario | E2E: pago doble con la misma `Idempotency-Key`. |
| API7 SSRF | No se aceptan URLs del cliente. Webhooks salientes (v2) con lista blanca | Se revisa en code review. |
| API8 Configuración insegura | Config falla rápido (ya) + cabeceras (ya) + P6 + ZAP (P10) | E2E de cabeceras + ZAP. |
| API9 Inventario | OpenAPI es la única fuente de rutas; una ruta sin contrato = CI rojo | Go: router y contrato coinciden. |
| API10 Consumo inseguro de APIs | Fase 3: webhook de Wompi con firma, marca de tiempo y antirreplay | Go: firma inválida, repetida o vieja → rechazo. |

Inyección SQL: sqlc con parámetros, sin SQL armado con strings; gosec lo vigila. XSS: la API solo emite JSON con CSP `default-src 'none'`, y en el frontend React escapa por defecto, con una CSP con nonce en la fase 5.

## 5. Registro de puntos

### P1 · Arnés Playwright (10-dic-2026) ✅

- **Entorno:** `compose.e2e.yml` levanta la **imagen de producción** en `ENTORNO=prod`, con:
  - `read_only`, `cap_drop: ALL` y `no-new-privileges`;
  - Postgres en tmpfs y Valkey sin publicar puertos.

  Solo la API es alcanzable, en `127.0.0.1:8095`. `make e2e` levanta, prueba y apaga.
- **Suite:** 34 pruebas de caja negra en `e2e/tests/`:
  - salud;
  - cabeceras en 200/404/405;
  - huella del servidor;
  - problem+json;
  - TRACE;
  - fugas de tecnología;
  - X-Request-ID hostil;
  - CORS con 4 orígenes hostiles (con y sin preflight);
  - 413 y 431.

  Los ataques de protocolo van por **socket crudo** (`tests/crudo.ts`): CRLF, CL.TE, TE ofuscado/doble/con espacio, doble Content-Length y falta de Host.
- **TDD:** las pruebas se escribieron primero y fallaron por no tener objetivo. Al levantar el entorno, 2 siguieron en rojo:
  1. El 413 en `/v1` era un fallo real (H13). Se escribió primero la prueba Go `TestLimiteDeCuerpoAplicaAunqueNoHayaRutas`, que falló, y después se movió `limitarCuerpo` a la cadena global.
  2. CRLF estaba mal planteada: Playwright se niega a enviar un salto de línea en una cabecera, así que se pasó a socket crudo.
- **Decisión sobre CL+TE:** Go aplica el RFC 9112, de modo que `Transfer-Encoding` manda y `Content-Length` se descarta. Caddy y Cloudflare hacen lo mismo, así que no hay desincronización entre proxy y API. La prueba fija ese corte exacto: si un día cambia, falla.
- **Cadena de suministro de la suite:** versiones exactas, `npm ci` con `ignore-scripts` y Actions fijadas por SHA.
