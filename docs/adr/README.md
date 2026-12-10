# Registros de decisiones de arquitectura (ADR)

Cada decisión que cuesta revertir queda escrita aquí: qué se decidió, por qué y
qué se descartó. Si una decisión cambia, se escribe un ADR nuevo que la
reemplaza; los viejos no se editan.

| # | Decisión | Estado |
|---|---|---|
| [0001](0001-monolito-modular.md) | Monolito modular en Go, no microservicios | Aceptada |
| [0002](0002-postgres-rls-dos-roles.md) | Un solo Postgres, multi-tenant con RLS y dos roles | Aceptada |
| [0003](0003-openapi-contract-first.md) | OpenAPI 3.1 como contrato y fuente de verdad | Aceptada |
| [0004](0004-river-en-vez-de-rabbitmq.md) | Jobs con River sobre Postgres en vez de RabbitMQ | Aceptada |
