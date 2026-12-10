# 0004 · Jobs con River sobre Postgres en vez de RabbitMQ

- **Estado:** aceptada · 10-dic-2026 · se implementa en la fase 3

## Contexto
Hay trabajo en segundo plano: causar las cuotas el día 1, calcular intereses de
mora, enviar correos y recordatorios, generar PDFs, procesar webhooks de Wompi.
El código viejo tenía RabbitMQ en el compose sin usarlo.

## Decisión
Usar **River** (cola de jobs sobre Postgres) en un proceso `worker` del mismo binario.

## Consecuencias
- ✅ **Encolar dentro de la misma transacción** que el cambio de negocio: si el
  pago se registra, el correo de confirmación queda encolado; si la transacción
  falla, no queda nada. Es el patrón *outbox* sin infraestructura extra.
- ✅ Reintentos con backoff, jobs únicos, cron y UI de administración incluidos.
- ✅ Un servicio menos que operar, monitorear y respaldar.
- ⚠️ La carga de jobs vive en Postgres. Para este volumen es irrelevante; si algún
  día no lo es, se migra a NATS JetStream.

## Descartado
- **RabbitMQ / NATS ahora:** otro servicio con estado, y sin encolado transaccional.
- **Goroutines sueltas:** se pierden con cada reinicio y no reintentan.
