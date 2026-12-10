# Atajos del día a día. Cada objetivo es una línea que se puede copiar a mano.
#
# Si no tienes Go instalado, todo corre dentro de golang:1.26 con Docker
# (la misma versión del CI), con la caché en ~/go.
GO_LOCAL := $(shell command -v go 2>/dev/null)
UIDGID   := $(shell id -u):$(shell id -g)
LINT_VERSION = v2.15.0

# Desarrollo: la API apunta a la infraestructura de compose.dev.yml.
DB_APP   = postgres://hexal_app:app-local@localhost:5452/hexal?sslmode=disable
DB_OWNER = postgres://hexal_owner:owner-local@localhost:5452/hexal?sslmode=disable
DEV_ENV  = ENTORNO=dev PUERTO=8081 NIVEL_LOG=debug \
	DATABASE_URL=$(DB_APP) DATABASE_URL_MIGRACIONES=$(DB_OWNER) \
	VALKEY_URL=redis://:valkey-local@localhost:6390/0
TEST_ENV = HEXAL_TEST_DATABASE_URL=$(DB_APP) HEXAL_TEST_DATABASE_URL_MIGRACIONES=$(DB_OWNER)

DOCKER_GO = docker run --rm -i -u $(UIDGID) --network host -v $(CURDIR):/src -w /src \
	-v $(HOME)/go:/go -e GOCACHE=/go/cache -e GOFLAGS=-buildvcs=false \
	$(foreach v,$(DEV_ENV) $(TEST_ENV),-e $(v)) golang:1.26 go

ifeq ($(GO_LOCAL),)
GO = $(DOCKER_GO)
else
GO = $(DEV_ENV) $(TEST_ENV) go
endif

.PHONY: ayuda infra infra-down infra-reset run test test-unit cobertura lint vuln fmt build imagen e2e e2e-up e2e-down e2e-deps

ayuda:            ## Lista los objetivos
	@grep -E '^[a-z-]+:.*## ' $(MAKEFILE_LIST) | awk -F':.*## ' '{printf "  \033[36m%-12s\033[0m %s\n", $$1, $$2}'

infra:            ## Postgres, Valkey, MinIO, Mailpit y Gotenberg (espera a que estén sanos)
	docker compose -f compose.dev.yml up -d --wait

infra-down:       ## Apaga la infraestructura (los datos quedan)
	docker compose -f compose.dev.yml down

infra-reset:      ## Apaga y BORRA los datos de desarrollo
	docker compose -f compose.dev.yml down -v

run: infra        ## API en http://localhost:8081 (Mailpit en http://localhost:8035)
	$(GO) run ./cmd/api

test: infra       ## vet + pruebas con -race, incluida la integración con Postgres
	$(GO) vet ./...
	$(GO) test -race -count=1 ./...

test-unit:        ## Solo pruebas unitarias, sin infraestructura
	$(GO) test -race -count=1 ./internal/platform/config/... ./internal/platform/web/...

cobertura: infra  ## Reporte de cobertura
	$(GO) test -count=1 -coverprofile=coverage.out ./...
	$(GO) tool cover -func=coverage.out

lint:             ## golangci-lint, misma versión que el CI
	docker run --rm -u $(UIDGID) -v $(CURDIR):/src -w /src -v $(HOME)/go:/go \
		-e GOCACHE=/go/cache -e GOLANGCI_LINT_CACHE=/go/lintcache -e GOFLAGS=-buildvcs=false \
		golangci/golangci-lint:$(LINT_VERSION) golangci-lint run

vuln:             ## govulncheck: dependencias y stdlib con vulnerabilidades conocidas
	$(GO) run golang.org/x/vuln/cmd/govulncheck@latest ./...

fmt:              ## Formatea el código
	$(GO) fmt ./...

build:            ## Binario local en ./bin/api
	$(GO) build -trimpath -o bin/api ./cmd/api

imagen:           ## Imagen de producción local
	docker build --target prod --build-arg VERSION=local -t hexal-api:local .

# --- E2E (Playwright, caja negra contra la imagen de producción) ---
E2E = docker compose -f $(CURDIR)/compose.e2e.yml
# Contraseñas aleatorias por corrida (hex: sin caracteres que rompan una URL).
ifndef E2E_CLAVE_OWNER
E2E_CLAVE_OWNER := $(shell od -An -N16 -tx1 /dev/urandom | tr -d ' \n')
E2E_CLAVE_APP := $(shell od -An -N16 -tx1 /dev/urandom | tr -d ' \n')
E2E_CLAVE_VALKEY := $(shell od -An -N16 -tx1 /dev/urandom | tr -d ' \n')
endif
export E2E_CLAVE_OWNER E2E_CLAVE_APP E2E_CLAVE_VALKEY

e2e-deps:         ## Instala las dependencias de Playwright (npm ci, sin scripts)
	cd e2e && npm ci --no-audit --no-fund

e2e-up:           ## Levanta la imagen de producción en http://127.0.0.1:8095
	$(E2E) up -d --build --wait

e2e-down:         ## Apaga y borra el entorno E2E
	$(E2E) down -v

e2e: e2e-up       ## Pruebas Playwright; si fallan, deja los logs de la API en e2e/api.log
	cd e2e && npx playwright test || { $(E2E) logs api > api.log 2>&1; $(E2E) down -v; exit 1; }
	$(E2E) down -v
