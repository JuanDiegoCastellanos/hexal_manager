# Política de seguridad

## Reportar una vulnerabilidad

**No abras un issue público.** Usa el reporte privado de GitHub:
pestaña **Security → Report a vulnerability** de este repositorio.

Incluye:
- qué encontraste y dónde (endpoint, archivo, versión);
- cómo reproducirlo;
- el impacto que ves.

Respondemos en un máximo de 72 horas.

## Qué hace el proyecto por su cuenta

| Capa | Medida |
|---|---|
| Datos | Row Level Security por copropiedad; la API corre con un rol sin privilegios (ver [ADR 0002](docs/adr/0002-postgres-rls-dos-roles.md)) |
| HTTP | Cabeceras restrictivas (CSP, HSTS, nosniff, frame-deny), CORS con lista blanca, límite de cuerpo, plazos por petición |
| Errores | RFC 9457; los 500 nunca exponen detalles internos, solo un `requestId` |
| Secretos | Nunca en git; la configuración falla al arrancar si falta algo o si es insegura en producción |
| Imagen | Distroless, usuario `nonroot`, sin shell |
| CI | golangci-lint + gosec, govulncheck, gitleaks, Trivy (código, Dockerfile e imagen); acciones fijadas por SHA |
| Dependencias | Dependabot semanal |

## Versiones con soporte

Solo la última versión publicada recibe parches de seguridad.
