# Binario estático en una imagen sin shell ni gestor de paquetes, como usuario
# sin privilegios. En desarrollo la API corre con `make run`, no aquí.

FROM golang:1.26-bookworm AS base
WORKDIR /src
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download

# --- compilación ---
FROM base AS build
COPY . .
ARG VERSION=dev
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 go build -trimpath -buildvcs=false \
    -ldflags="-s -w -X main.version=${VERSION}" \
    -o /bin/api ./cmd/api

# --- producción ---
FROM gcr.io/distroless/static-debian12:nonroot AS prod
LABEL org.opencontainers.image.source="https://github.com/JuanDiegoCastellanos/hexal_manager" \
      org.opencontainers.image.title="hexal-api" \
      org.opencontainers.image.licenses="MIT"
COPY --from=build /bin/api /api
USER nonroot:nonroot
EXPOSE 8080
HEALTHCHECK --interval=10s --timeout=4s --start-period=20s --retries=3 CMD ["/api", "salud"]
ENTRYPOINT ["/api"]
