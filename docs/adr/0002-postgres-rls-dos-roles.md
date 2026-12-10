# 0002 · Un solo Postgres, multi-tenant con RLS y dos roles

- **Estado:** aceptada · 10-dic-2026

## Contexto
Los clientes son conjuntos que se autoadministran y empresas administradoras con
muchos conjuntos (tenant de dos niveles: `organizacion → copropiedad`). Una fuga
de datos entre conjuntos (cartera, documentos de identidad) sería el peor
incidente posible para el negocio. El código viejo mezclaba MySQL, MongoDB y Redis.

## Decisión
- **PostgreSQL 18** como única base de datos (trae `uuidv7()` nativo).
- **Esquema compartido** con `copropiedad_id` en cada tabla de negocio.
- **Row Level Security** en todas esas tablas. La API fija, en cada transacción,
  las copropiedades permitidas para la sesión (`SET LOCAL`), y las políticas filtran por ellas.
- **Dos roles:**
  - `hexal_owner`: dueño del esquema; solo migra al arrancar.
  - `hexal_app`: con el que corre la API. No es superusuario, no tiene
    `BYPASSRLS`, no es dueño de nada y solo tiene DML. La migración 00001 se
    niega a correr si el rol tiene privilegios de más.
- `statement_timeout` e `idle_in_transaction_session_timeout` por conexión.

## Consecuencias
- ✅ Aunque el código olvide un `WHERE copropiedad_id = …`, Postgres no devuelve filas ajenas.
- ✅ Un bug de inyección SQL no puede hacer `DROP TABLE`.
- ⚠️ Cada transacción debe fijar el contexto de tenant: se centraliza en un helper de `platform/db` (fase 1), con pruebas de aislamiento por endpoint.
- ⚠️ La infraestructura debe crear `hexal_app` antes de migrar (`deploy/postgres/roles.sh`).

## Descartado
- **Base por tenant:** aislamiento máximo, pero las migraciones y los backups se multiplican por N.
- **Esquema por tenant:** el mismo problema, más el catálogo de Postgres inflado.
- **Solo filtros en el código:** un olvido basta para tener una fuga.
