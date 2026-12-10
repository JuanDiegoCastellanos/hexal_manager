<div align="center">

<img src="banner.png" alt="Hexal Manager" width="640">

# Hexal Manager

**Administración de propiedad horizontal**: conjuntos, cartera, pagos, comunicados, PQRS, reservas y portería.
Un producto de **HexalSoft** · Colombia (Ley 675 de 2001).

[![CI](https://github.com/JuanDiegoCastellanos/hexal_manager/actions/workflows/ci.yml/badge.svg)](https://github.com/JuanDiegoCastellanos/hexal_manager/actions/workflows/ci.yml)
![Go](https://img.shields.io/badge/Go-1.26-00ADD8?logo=go&logoColor=white)
![PostgreSQL](https://img.shields.io/badge/PostgreSQL-18-4169E1?logo=postgresql&logoColor=white)
![OpenAPI](https://img.shields.io/badge/OpenAPI-3.1-6BA539?logo=openapiinitiative&logoColor=white)
![Licencia](https://img.shields.io/badge/licencia-MIT-green)

</div>

---

> 🚧 **En reconstrucción (v1).** El código de 2024 quedó en el tag
> [`legacy-2024`](https://github.com/JuanDiegoCastellanos/hexal_manager/tree/legacy-2024).
> El análisis está en [`docs/01-ANALISIS.md`](docs/01-ANALISIS.md) y la hoja de ruta en [`docs/02-PLAN.md`](docs/02-PLAN.md).

## Stack

| | |
|---|---|
| API | Go 1.26 · chi · contrato [OpenAPI 3.1](api/openapi.yaml) |
| Datos | PostgreSQL 18 con Row Level Security · pgx · sqlc · goose |
| Caché | Valkey |
| Jobs | River (sobre Postgres) |
| Archivos | S3 (MinIO / Cloudflare R2) |
| Observabilidad | slog JSON · OpenTelemetry |
| Producción | Distroless · Cloudflare Tunnel · GitHub Actions |

Las decisiones y sus porqués están en [`docs/adr/`](docs/adr/).

## Desarrollo

Requisitos: **Docker** y **make**. Go es opcional: sin él, todo corre dentro de `golang:1.26`.

```bash
make infra   # Postgres, Valkey, MinIO, Mailpit, Gotenberg
make run     # API en http://localhost:8081
make test    # vet + pruebas con -race (incluye integración con Postgres)
make lint    # golangci-lint (con gosec)
make e2e-deps && make e2e  # Playwright: ataques de caja negra contra la imagen de producción
make vuln    # govulncheck
make ayuda   # todos los objetivos
```

| Servicio | URL local |
|---|---|
| API | http://localhost:8081/healthz · `/readyz` |
| Mailpit (correos) | http://localhost:8035 |
| MinIO (consola) | http://localhost:9041 |
| Postgres | `localhost:5452` (roles `hexal_owner` / `hexal_app`) |

## Estructura

```
api/openapi.yaml          contrato de la API (fuente de verdad)
cmd/api/                  arranque: aquí se cablea todo
internal/platform/        transversal: config, db, cache, web, telemetria
internal/modules/         módulos de negocio (desde la fase 1)
deploy/                   scripts de infraestructura
docs/                     análisis, plan y ADRs
```

## Seguridad

Ver [SECURITY.md](SECURITY.md). Las vulnerabilidades se reportan en privado, nunca en un issue público.

## Licencia

[MIT](LICENSE) © Juan Diego Castellanos · HexalSoft
