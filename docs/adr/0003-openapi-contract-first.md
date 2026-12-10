# 0003 · OpenAPI 3.1 como contrato y fuente de verdad

- **Estado:** aceptada · 10-dic-2026

## Contexto
La v1 incluye un frontend (panel admin + PWA) que consume la API. Sin un
contrato, los tipos del front y del back se desincronizan y los permisos por
endpoint dependen de que nadie los olvide.

## Decisión
- `api/openapi.yaml` es la fuente de verdad. Un endpoint que no está ahí no existe.
- Desde la fase 1:
  - **oapi-codegen** (modo *strict server*) genera los tipos y las interfaces Go
    de cada operación, y valida las peticiones contra el contrato;
  - se genera el SDK TypeScript del frontend desde el mismo archivo;
  - cada operación declara `x-permiso`. Un chequeo en CI falla si alguna no lo
    tiene, y el middleware de autorización lo lee del contrato.
- Errores siempre RFC 9457 (`application/problem+json`).

## Consecuencias
- ✅ Front y back comparten tipos. Un cambio que rompe el contrato rompe el build.
- ✅ La documentación de la API siempre está al día, porque es el código.
- ⚠️ Escribir YAML antes que Go exige disciplina. Compensa.

## Descartado
- **Code-first con anotaciones (swag):** la documentación queda como subproducto y se desvía.
- **gRPC / Connect:** excelente entre servicios, pero el cliente principal es un navegador.
