package web

import (
	"context"
	"log/slog"
	"net/http"
	"sync"
	"time"
)

// Dependencia es algo sin lo cual la API no puede atender: Postgres, Valkey…
type Dependencia struct {
	Nombre    string
	Verificar func(context.Context) error
}

// vivo (/healthz) solo dice que el proceso responde. Lo usa Docker para
// reiniciar el contenedor; no debe depender de nada externo o una caída de la
// base reiniciaría la API en bucle.
func vivo(version string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		Responder(w, http.StatusOK, map[string]string{"estado": "ok", "version": version})
	}
}

// listo (/readyz) comprueba de verdad cada dependencia, en paralelo y con
// plazo corto. Si una falla responde 503 y el despliegue no da paso a esta
// versión. Al cliente solo le dice qué falló; el porqué va al log.
func listo(version string, deps []Dependencia) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx, cancelar := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancelar()

		var (
			mu       sync.Mutex
			wg       sync.WaitGroup
			estados  = make(map[string]string, len(deps))
			todoBien = true
		)
		for _, d := range deps {
			wg.Go(func() {
				err := d.Verificar(ctx)
				mu.Lock()
				defer mu.Unlock()
				if err != nil {
					todoBien = false
					estados[d.Nombre] = "caido"
					slog.ErrorContext(ctx, "readyz: dependencia caída", "dependencia", d.Nombre, "error", err)
					return
				}
				estados[d.Nombre] = "ok"
			})
		}
		wg.Wait()

		codigo, estado := http.StatusOK, "ok"
		if !todoBien {
			codigo, estado = http.StatusServiceUnavailable, "degradado"
		}
		Responder(w, codigo, map[string]any{"estado": estado, "version": version, "dependencias": estados})
	}
}
