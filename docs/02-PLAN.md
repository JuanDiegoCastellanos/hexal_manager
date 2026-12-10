# Hexal Manager v1 · Plan de construcción a producción

> Objetivo: **primera versión en producción** de un SaaS de administración de propiedad horizontal (Colombia, Ley 675 de 2001),
> multi-conjunto, seguro por diseño, rápido y barato de operar.
> Principio rector: **monolito modular bien hecho > microservicios a medias.** Se parte en servicios solo cuando la medición lo pida.

---

## 1. Alcance de la v1 (MVP vendible)

| Módulo | Incluye en v1 | Queda para v2+ |
|---|---|---|
| **Organizaciones y copropiedades (tenant)** | Administradora u organización que agrupa conjuntos; conjunto, torres/bloques, unidades, **coeficiente de copropiedad**, parqueaderos, depósitos, zonas comunes | Multi-sede, plantillas |
| **Personas y accesos** | Propietarios, residentes, arrendatarios; roles: `superadmin`, `administrador`, `consejo`, `contador`, `porteria`, `residente`; invitaciones por correo | SSO empresarial |
| **Cartera** | Cuota de administración mensual por coeficiente, cuotas extraordinarias, registro de pagos, **estado de cuenta**, intereses de mora configurables, paz y salvo en PDF | Facturación electrónica DIAN, conciliación bancaria automática |
| **Pagos en línea** | Wompi (PSE, Nequi, tarjeta) con webhook firmado | Débito automático, Bre-B |
| **Comunicados** | Circulares con adjuntos, confirmación de lectura, notificación por correo y push web | WhatsApp Business, SMS |
| **PQRS / Incidentes** | Radicado, estados, prioridad, asignación, fotos, SLA | Proveedores de mantenimiento |
| **Reservas** | Zonas comunes con reglas (horario, aforo, anticipación, costo, depósito) | Pago de reserva en línea |
| **Portería** | Visitantes (pre-autorización con QR), paquetería, vehículos y placas | Lectura de placas (LPR), control de acceso físico |
| **Documentos** | Reglamento, actas, manuales (S3) | Firma electrónica |
| **Auditoría** | Bitácora inmutable de acciones sensibles | Exportes para revisoría fiscal |
| **Asambleas** | — | Quórum y votación por coeficiente (v2: es el gran diferenciador) |

**Clientes de la API:** panel web del administrador + PWA para residentes y portería (fase 5). Las apps nativas van en v2.

---

## 2. Stack recomendado

### Backend

| Capa | Elección | Por qué |
|---|---|---|
| Lenguaje | **Go 1.26** | Binario estático, bajo consumo, concurrencia nativa. Es el mismo que guaugo-api. |
| HTTP | `net/http` + **chi v5** | Estándar, sin magia, compatible con todo middleware. Probado en GuauGo. |
| Contrato | **OpenAPI 3.1 contract-first** + `oapi-codegen` (strict server) | Una sola fuente de verdad: valida requests, genera tipos Go y el SDK TypeScript del frontend. |
| Base de datos | **PostgreSQL 18** | Una sola BD (se va MySQL + Mongo). Trae `uuidv7()` nativo. JSONB cuando haga falta flexibilidad. |
| Acceso a datos | **pgx v5 + sqlc** | SQL real tipado y verificado en compilación. Sin ORM: más rápido y predecible. |
| Migraciones | **goose** (SQL, versionadas, embebidas en el binario) | Igual que GuauGo. |
| Multi-tenancy | Esquema compartido + `copropiedad_id` + **Row Level Security** | El aislamiento entre conjuntos lo garantiza Postgres, no solo el código. |
| Caché / rate limit | **Valkey** (fork libre de Redis) | Sesiones calientes, rate limiting distribuido, idempotencia. |
| Jobs / colas | **River** (cola sobre Postgres) | Se va RabbitMQ. Jobs transaccionales (*outbox* gratis), reintentos, cron (generar cuotas el día 1, recordatorios). |
| Archivos | S3-compatible: **MinIO** (self-host) o **Cloudflare R2** | URLs prefirmadas: los archivos no pasan por la API. |
| Correo | `go-mail` + SMTP transaccional (Resend / Amazon SES) | Mismo patrón que GuauGo. |
| PDFs | Plantillas HTML → **Gotenberg** (Chromium headless en contenedor) | Recibos y paz y salvo bonitos sin pelear con librerías PDF. |
| Validación | Validación del contrato OpenAPI + reglas de dominio en Go | Doble barrera. |
| Config | Variables de entorno leídas con la librería estándar + validación al arrancar (todos los errores juntos) | *Fail fast*, cero dependencias. Igual que GuauGo. |
| Logs | **`log/slog`** JSON con `request_id`, `tenant_id`, `user_id` | Estándar de la librería, cero dependencias. |
| Telemetría | **OpenTelemetry** (trazas + métricas) → Grafana (Tempo, Prometheus, Loki) o Grafana Cloud free | Ver p95 por endpoint y queries lentas. |
| Errores | **Sentry** (o GlitchTip self-host) | Alertas con stack trace. |
| Dinero | `int64` en **centavos** + tipo `Money` propio | Cero `float`. |
| IDs | **UUIDv7** | Ordenables (índices felices) y no enumerables. |
| Tiempo | `timestamptz` UTC; se presenta en `America/Bogota` | Sin bugs de zona horaria. |

### Arquitectura del código (monolito modular)

```
hexal_manager/
├── api/openapi.yaml            # contrato (fuente de verdad)
├── cmd/
│   ├── api/                    # servidor HTTP
│   ├── worker/                 # jobs River (mismo binario, otro modo)
│   └── hexalctl/               # CLI admin: migrar, seed, crear superadmin
├── internal/
│   ├── platform/               # transversal: config, db, auth, http, telemetry, money, ids
│   └── modules/
│       ├── copropiedad/        # cada módulo: domain/ app/ store/ http/
│       ├── identidad/
│       ├── cartera/
│       ├── pagos/
│       ├── comunicados/
│       ├── pqrs/
│       ├── reservas/
│       ├── porteria/
│       └── documentos/
├── db/
│   ├── migrations/             # goose
│   └── queries/                # sqlc
├── deploy/                     # Dockerfile, compose de dev
└── docs/
```

Regla: **un módulo no importa los internos de otro.** Se comunican por interfaces de `app/` o por eventos River. Así, si un día `pagos` necesita ser servicio aparte, se extrae sin cirugía.

---

## 3. Seguridad (meta: OWASP ASVS nivel 2)

**Identidad y sesiones**
- Contraseñas con **Argon2id** (parámetros OWASP), validadas contra listas de contraseñas filtradas (k-anonymity con HIBP).
- **Sesiones opacas** (token aleatorio de 256 bits, guardado *hasheado* en BD y cacheado en Valkey), revocables al instante. Web: cookie `HttpOnly; Secure; SameSite=Lax` + protección CSRF. Móvil: bearer token.
- **MFA TOTP obligatorio** para `administrador`, `contador` y `superadmin`. **Passkeys (WebAuthn)** en fase 6.
- Bloqueo progresivo por intentos fallidos, alertas de inicio de sesión nuevo, flujo de reset con tokens de un solo uso.

**Autorización**
- RBAC por copropiedad: un usuario puede ser `residente` en un conjunto y `administrador` en otro.
- Permisos declarados por operación en el contrato (`x-permission: cartera.pagos.registrar`) y verificados por middleware generado: ningún endpoint queda sin permiso por olvido.
- **RLS en Postgres** como segunda barrera contra fugas entre conjuntos. Test automático: "un usuario del conjunto A nunca ve datos del B" en cada endpoint.

**Plataforma**
- Rate limiting por IP, por usuario y por tenant (Valkey, *sliding window*). Límites estrictos en login.
- Headers: HSTS, CSP estricta, `X-Content-Type-Options`, `Referrer-Policy`. CORS con lista blanca.
- Límites de tamaño de body, timeouts en el servidor (`ReadHeaderTimeout`, etc.) y `context` con deadline en cada query.
- Webhooks de Wompi verificados por firma + **idempotencia** (tabla `idempotency_keys`).
- Archivos: validación de tipo real (magic bytes), tamaño máximo, nombres aleatorios, URLs prefirmadas de corta vida.
- Datos personales (Ley 1581 de habeas data): cifrado en columna para documento de identidad y teléfono (AES-GCM, llave en secreto), política de tratamiento, exportar y borrar datos.
- **Auditoría** append-only: quién, qué, cuándo, desde qué IP, valor anterior y nuevo.

**Cadena de suministro (CI)**
- `golangci-lint` (incluye gosec), **`govulncheck`**, **gitleaks**, **Trivy** (imagen + IaC), Renovate/Dependabot.
- Imagen **distroless nonroot**, filesystem read-only, sin shell. SBOM (syft) y firma de imagen (cosign).
- Secretos: nunca en git. `.env.prod` generado en el servidor (patrón guaugo-infra) o **SOPS + age**.

---

## 4. Rendimiento (metas medibles)

| Métrica | Meta v1 |
|---|---|
| p95 latencia lecturas | < 50 ms |
| p95 latencia escrituras | < 150 ms |
| Arranque en frío | < 1 s |
| Memoria en reposo | < 60 MB |
| Throughput (1 vCPU) | > 1.500 req/s en lecturas cacheables |
| Imagen Docker (comprimida) | < 30 MB · **fase 0: 9,7 MB** |

Cómo se logra:
- sqlc + pgx (sin reflexión), pool de conexiones ajustado e **índices compuestos que empiezan por `copropiedad_id`**.
- Paginación **keyset** (cursor por UUIDv7), nunca `OFFSET`.
- Estados de cuenta materializados (actualizados por jobs) en lugar de sumar el histórico en cada request.
- ETags / `Cache-Control` en catálogos. Compresión gzip/zstd.
- **Prueba de carga con k6** en CI antes de cada release mayor y **pprof** protegido para perfilar.

---

## 5. Calidad y pruebas

| Tipo | Herramienta | Qué cubre |
|---|---|---|
| Unitarias | `testing` + `testify` | Dominio: cálculo de cuotas, mora, reglas de reserva |
| Integración | **testcontainers-go** (Postgres real) | Queries sqlc, RLS, migraciones |
| Contrato | Validación de respuestas contra `openapi.yaml` | El API no se desvía del contrato |
| Seguridad | Suite de aislamiento entre tenants + permisos por endpoint | IDOR, escalamiento de privilegios |
| Fuzzing | `go test -fuzz` | Parsers, dinero, importadores CSV |
| Carga | **k6** | Metas de la sección 4 |
| E2E | Playwright (cuando exista el frontend) | Flujos críticos: pagar, reservar, radicar PQRS |

Meta: **≥ 80 % de cobertura en `domain/` y `app/`**. CI en verde como requisito para hacer merge.

---

## 6. Infraestructura y despliegue

Se reutiliza el patrón ya probado en **guaugo-infra**:

```mermaid
flowchart LR
  U((Usuarios)) -->|HTTPS| CF[Cloudflare<br/>WAF + DNS + caché]
  CF -->|túnel saliente| T[cloudflared]
  T --> C[Caddy]
  C --> A[hexal-api]
  A --> P[(Postgres 18)]
  A --> V[(Valkey)]
  A --> S[(MinIO / R2)]
  W[hexal-worker<br/>River] --> P
  W --> G[Gotenberg PDF]
  GH[GitHub Actions] -.->|runner self-hosted| A
```

- **Nada expuesto a internet**: solo el túnel de Cloudflare (WAF y anti-DDoS incluidos).
- Repo **`hexal-infra`** (o carpeta `deploy/`) con compose de producción, `make up/logs/backup`.
- Releases: tag `vX.Y.Z` → build multi-arch → push a **ghcr.io** → el runner hace `compose pull && up` → health check → rollback automático si falla.
- **Backups**: `pgBackRest` o `WAL-G` con PITR a R2 (cifrados), retención de 30 días. **Simulacro de restauración mensual** (un backup no probado no es backup).
- Entornos: `local` (compose) → `staging` (mismo servidor, otra red) → `prod`.
- Escala futura: cuando haga falta, Postgres administrado (Neon/RDS) y la API en varias réplicas detrás del túnel. El diseño *stateless* ya lo permite.

**Costo estimado v1:** un VPS de 4 vCPU / 8 GB (~USD 10–25/mes) + Cloudflare free + R2 (centavos) + dominio.

---

## 7. Fases y entregables

> Estimación para un desarrollador con Claude como copiloto. Cada fase termina con algo **desplegado y demostrable**.

### Fase 0 · Cimientos (semana 1) ✅ 10-dic-2026
- [x] Tag `legacy-2024` sobre `main`. Se trabaja en ramas por fase (`fase-0/cimientos`…) con PR a `main`.
- [x] Módulo `github.com/JuanDiegoCastellanos/hexal_manager`, Go 1.26.
- [x] Estructura de carpetas, Makefile (funciona sin Go local, vía Docker), `compose.dev.yml` (Postgres 18, Valkey 8, MinIO, Gotenberg, Mailpit).
- [x] CI: gofmt, vet, pruebas con `-race` e integración con Postgres, golangci-lint + gosec, govulncheck, gitleaks, Trivy (código e imagen). Acciones fijadas por SHA. Dependabot.
- [x] `platform/`: config validada, slog JSON con `trace_id`, OpenTelemetry opcional, pool pgx con `statement_timeout`, migraciones goose embebidas con lock, Valkey, servidor con timeouts y apagado ordenado, `/healthz` y `/readyz`, errores RFC 9457, cabeceras de seguridad, CORS con lista blanca, límite de cuerpo, request ID.
- [x] Dos roles de Postgres (`hexal_owner` migra, `hexal_app` sin privilegios ni BYPASSRLS), verificados por prueba.
- [x] Imagen distroless `nonroot` con HEALTHCHECK sin shell.
- [x] `api/openapi.yaml` inicial y ADRs 0001–0004 en `docs/adr/`.

### Fase 1 · Identidad y tenant (semanas 2–3)
- [ ] Esquema: `organizaciones`, `copropiedades`, `usuarios`, `personas`, `membresias(rol)`, `sesiones`, `auditoria`.
- [ ] RLS activado + middleware que fija `app.copropiedad_id` por transacción.
- [ ] Registro por invitación, login, logout, reset, MFA TOTP, rate limiting.
- [ ] Middleware de permisos generado desde OpenAPI.
- [ ] Suite de pruebas de aislamiento entre tenants.

### Fase 2 · Estructura del conjunto (semana 4)
- [ ] Torres, unidades (con coeficiente; validar que sumen 100 %), parqueaderos, depósitos, zonas comunes, vehículos (placa alfanumérica validada).
- [ ] Relación persona↔unidad (propietario / residente / arrendatario, con fechas).
- [ ] Importador CSV/Excel de unidades y residentes (clave para el onboarding de clientes).

### Fase 3 · Cartera y pagos (semanas 5–7) ← *el corazón del negocio*
- [ ] Conceptos de cobro, cuotas ordinarias por coeficiente, extraordinarias.
- [ ] Job mensual de causación (River cron) + intereses de mora.
- [ ] Libro de movimientos **append-only** (doble partida simple: cargos y abonos), estado de cuenta, paz y salvo PDF.
- [ ] Wompi: link de pago, webhook firmado, idempotencia, conciliación.
- [ ] Reportes: cartera por edades, recaudo del mes.

### Fase 4 · Operación diaria (semanas 8–9)
- [ ] Comunicados + confirmación de lectura + correo/push.
- [ ] PQRS con radicado, estados, SLA y adjuntos.
- [ ] Reservas con reglas y calendario.
- [ ] Portería: visitantes con QR, paquetería, registro de vehículos.
- [ ] Documentos del conjunto.

### Fase 5 · Frontend (semanas 8–11, en paralelo)
- [ ] Panel admin + PWA de residentes y portería: **Next.js + TypeScript + Tailwind**, con el SDK generado desde OpenAPI (mismo stack que olenna-web y habits).

### Fase 6 · Endurecimiento y salida (semanas 11–12)
- [ ] Pruebas de carga k6 contra las metas.
- [ ] Revisión de seguridad (checklist ASVS + `/security-review` + pentest básico con OWASP ZAP).
- [ ] Backups + simulacro de restauración, alertas (uptime, errores, disco, latencia).
- [ ] Política de privacidad / tratamiento de datos, términos.
- [ ] Piloto con **1 conjunto real** → feedback → v1.0.0.

**Total estimado: ~12 semanas a producción con un piloto.**

---

## 8. Decisiones tomadas (10-dic-2026)

| # | Decisión | Elección | Consecuencia en el diseño |
|---|---|---|---|
| 1 | Nombre | **Hexal Manager**, bajo la marca **HexalSoft** | Módulo `github.com/JuanDiegoCastellanos/hexal_manager`; posible dominio `manager.hexalsoft.com` |
| 2 | Mercado | Colombia (Ley 675, Ley 1581, Wompi, COP) | Se asume salvo que cambie |
| 3 | Cliente | **Ambos**: conjuntos autoadministrados **y** empresas administradoras | Tenant de dos niveles: `organizacion` (administradora o el propio conjunto) → `copropiedad`. Las membresías pueden ser a nivel organización (ven todos sus conjuntos) o a nivel copropiedad. RLS filtra por las copropiedades permitidas en la sesión. |
| 4 | Hosting | **VPS + Cloudflare Tunnel** (patrón guaugo-infra) | Docker Compose, runner self-hosted, imágenes en ghcr.io |
| 5 | Frontend | **Sí: API + web en la v1** | Fase 5 obligatoria: panel admin + PWA de residentes y portería en Next.js con SDK generado desde OpenAPI |
