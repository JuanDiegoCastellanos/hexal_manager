# Hexal Manager · Análisis del estado actual

> Fecha: 10-dic-2026 · Rama analizada: `main` (último commit 24-mar-2024, `base: implementin clean architecture`)
> Método: clon local, `go build`, `go vet` y `go test` en `golang:1.21` (Docker), lectura completa del código.

## 1. Resumen ejecutivo

| | |
|---|---|
| **Qué es** | Backend para administrar conjuntos residenciales (propiedad horizontal): unidades, residentes, parqueaderos, zonas comunes, reservas, incidentes, cobros. |
| **Tamaño** | ~1.300 líneas de Go, 59 commits, 18 entidades de dominio. |
| **¿Compila?** | ❌ No. `cmd/app` falla (7 errores). Los paquetes de `pkg/` compilan por separado. |
| **¿Tests?** | ✅ Pasan (`test/domain/entities`, `test/util/helpers`), pero solo prueban constructores. |
| **Endpoints reales** | 2: `GET /vehicles`, `POST /vehicles`, y no se pueden levantar. |
| **Persistencia** | No hay esquema, ni migraciones, ni conexión a BD. |
| **Veredicto** | **Reescribir con el dominio como insumo.** El valor está en el *modelo de negocio*; el código no sirve de base para producción. |

## 2. Lo que sí vale la pena conservar

1. **La idea y el dominio.** El mapa de entidades es un buen punto de partida:
   - Propiedad: `Apartment`, `Lease`, `ParkingLot`, `ParkingSpace`, `SocialSpace`
   - Personas y permisos: `User`, `RealUser`, `Rol`, `Module`, `Operation` (RBAC por módulo/operación)
   - Operación: `Booking`, `Event`, `Incident`, `Service`, `Vehicle`
   - Dinero y avisos: `PaymentMethod`, `Receipt`, `NotificationMedia`
2. **La intención de capas** (domain → usecase → adapter → infrastructure).
3. **La separación `User` (credenciales) / `RealUser` (persona)**. Es correcta y se mantiene.

## 3. Errores de compilación

```
cmd/app/main.go:12  undefined: config
cmd/app/main.go:14  undefined: datastore
cmd/app/main.go:18  undefined: registry
cmd/app/main.go:21  *echo.Echo (v3) vs *echo/v4.Echo: tipos incompatibles
```

- `config`, `datastore` y `registry` nunca se crearon. El `main.go` parece copiado de una plantilla (`golang_clean_architecture`, igual que el Makefile).
- El router usa `labstack/echo` **v3** y el `main` usa **v4**.
- `cmd/seed` está comentado por completo.
- El `main.go` de la raíz es una prueba suelta de RabbitMQ con credenciales `guest:guest`.

## 4. Bugs de lógica (aunque compilara)

| Archivo | Problema | Impacto |
|---|---|---|
| `util/helpers/enum.go` `GetValue` | `err` se sobrescribe en cada vuelta del loop: **siempre** devuelve error. | Ninguna búsqueda de enum funciona. |
| `enum.go` `UpdateValue` | Modifica una copia (`enValue = paramValue`) y al final **siempre** pisa `err`. | Nunca actualiza nada y siempre falla. |
| `enum.go` `DeleteValue` | `Values[idx-1]` hace panic con idx=0 y con el último. Además **borra toda la lista** y deja solo 2 vecinos. | Pérdida de datos / panic. |
| `usecase/vehicle_usecase.go` | `GetAll(id string)` no coincide con la interfaz `GetAll()`, y no hay constructor. El struct **no implementa** `VehicleUseCase`. | No se puede cablear. |
| `vehicle_usecase.go` `Create/Update` | Revisa el cast antes que `err`, así que ante un error de BD responde "cast error" y esconde la causa. | Debug imposible. |
| `vehicle_usecase.go` | La transacción recibe `tx` pero el repositorio usa su propio `db`: **la transacción no envuelve nada**. | Sin atomicidad. |
| `adapter/repository/db.go` | Si `txFunc` falla hace `panic("error")`. | Un error de validación tumba el proceso (aunque `Recover` lo atrape, es un 500). |
| `adapter/repository/vehicle.go` `Update` | Busca por `id = LicensePlate` y luego hace `Updates(&vehicle)` con el registro **viejo**. | El update no cambia nada. |
| `adapter/repository/*` | Importa `gorm.io/gorm`, que no está declarado en `go.mod` como dependencia directa. | Build frágil. |
| `entities/vehicle.go` | `LicensePlate int64`, pero las placas colombianas son alfanuméricas (`ABC123`, `ABC12D`). | Modelo incorrecto. |

## 5. Problemas de diseño

**Datos y dominio**
- **No existe el tenant.** No hay `ResidentialComplex`/copropiedad, aunque `ParkingLot` y `SocialSpace` apuntan a un `ResidentialComplexID` que no existe. Es la entidad más importante del sistema.
- **Dinero en `float64`** (`Cost`, `TotalCost`, `RentalCost`): hay errores de redondeo garantizados en cartera.
- `EnumEntity` es una **interfaz con estado mutable** dentro de cada entidad: no serializa a JSON ni persiste. Los enums deben ser tipos cerrados (`type IncidentStatus string` + constantes + CHECK en BD).
- IDs `int64` secuenciales expuestos: son enumerables (IDOR). Mejor UUIDv7.
- Faltan conceptos clave de la propiedad horizontal en Colombia: **coeficiente de copropiedad**, torres/bloques, propietario vs residente vs arrendatario, cuotas de administración, cuotas extraordinarias, intereses de mora, asambleas y quórum.
- Relaciones 1:1 donde deberían ser N:M: `RealUser.VehicleId` (una persona tiene varios vehículos) y `ApartmentId` (un propietario puede tener varias unidades).

**Seguridad**
- `User.Password` se serializa en JSON (`json:"password"`) y no hay hashing.
- Credenciales en el código y en el Makefile (`root:root`, `guest:guest`).
- `dgrijalva/jwt-go` está **abandonado y tiene CVE** (CVE-2020-26160).
- No hay autenticación, autorización, validación de entrada, rate limiting ni CORS.

**Infraestructura**
- docker-compose con **Redis + MySQL + MongoDB + RabbitMQ** para 2 endpoints: complejidad sin beneficio.
- `go.mod` con dependencias que sobran (Hugo, godartsass, air como dependencia del módulo).
- Go 1.21 está fuera de soporte. La versión actual es la 1.26 (la que usa guaugo-api).
- Sin CI, sin Dockerfile de la app, sin config por entorno, sin logs estructurados, sin health checks.

**README**
- Promete microservicios, SQLC, alta disponibilidad, Gin, gorilla/mux y MongoDB. Nada de eso existe. Hay que reescribirlo.

## 6. Conclusión

| Opción | Pros | Contras |
|---|---|---|
| Arreglar lo existente | "Conserva historia" | Hay que cambiar el 90 %: tipos, enums, ORM, framework, IDs, auth. Arrastra deuda. |
| **Reescritura limpia en el mismo repo** ✅ | Arquitectura correcta desde el día 1. Se reutiliza el dominio. Historia preservada con un tag. | Más trabajo inicial (que de todas formas había que hacer). |

**Recomendación:** marcar el estado actual como `legacy-2024`, reescribir sobre una rama `v1` con el stack del plan (`02-PLAN.md`) y usar las entidades actuales como checklist del dominio. Además, reutilizar los patrones probados en **guaugo-api / guaugo-infra** (Go 1.26, pgx, goose, Cloudflare Tunnel, runner self-hosted) para no reinventar.
