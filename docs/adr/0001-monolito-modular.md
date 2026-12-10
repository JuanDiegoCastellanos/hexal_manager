# 0001 · Monolito modular en Go, no microservicios

- **Estado:** aceptada · 10-dic-2026

## Contexto
El código de 2024 prometía microservicios, pero tenía un solo CRUD. La v1 la
construye una persona con Claude como copiloto, y el tráfico inicial es de
decenas de conjuntos, no de millones de usuarios.

## Decisión
Un solo binario Go (`cmd/api`) dividido en módulos de negocio
(`internal/modules/<modulo>`) con fronteras estrictas:
- un módulo no importa los paquetes internos de otro;
- se comunican por interfaces de su capa `app/` o por eventos (jobs River);
- lo transversal vive en `internal/platform`.

El mismo binario puede correr como worker de jobs (`cmd/worker`, fase 3).

## Consecuencias
- ✅ Un despliegue, una base, transacciones ACID entre módulos, debug simple.
- ✅ Extraer un módulo a servicio aparte más adelante es mecánico, porque las fronteras ya existen.
- ⚠️ Hay que vigilar las fronteras: se agregará un chequeo de imports en CI (fase 1).

## Descartado
- **Microservicios desde el día 1:** red, versionado, trazas distribuidas y consistencia eventual sin necesidad.
