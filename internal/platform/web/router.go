// Package web arma el router HTTP: middleware común, chequeos de salud y el
// formato de respuestas y errores. Cada módulo de negocio registra sus rutas
// en el grupo /v1; aquí no hay rutas de negocio.
package web

import (
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
)

// Opciones del router.
type Opciones struct {
	Version      string
	OrigenesCORS []string
	ConfiarProxy bool
	HSTS         bool
	TopePeticion time.Duration
	MaxCuerpo    int64
	// Dependencias que /readyz comprueba.
	Dependencias []Dependencia
}

// Router monta lo común y le pasa el subrouter /v1 a `montar` para que cada
// módulo registre sus rutas. Las rutas viven con su módulo.
func Router(o Opciones, montar func(v1 chi.Router)) http.Handler {
	r := chi.NewRouter()

	// El orden importa: primero identificar la petición, después registrarla,
	// y recuperar panics lo más adentro posible para que se registren como 500.
	r.Use(requestID)
	r.Use(ipCliente(o.ConfiarProxy))
	r.Use(registro)
	r.Use(recuperar)
	r.Use(cabecerasSeguras(o.HSTS))
	r.Use(cors(o.OrigenesCORS))
	// Global y no en /v1: chi se salta los middlewares de un subrouter sin
	// rutas, y una protección no puede depender de que existan rutas.
	r.Use(limitarCuerpo(o.MaxCuerpo))

	r.Get("/healthz", vivo(o.Version))
	r.Get("/readyz", listo(o.Version, o.Dependencias))

	r.Route("/v1", func(v1 chi.Router) {
		v1.Use(tope(o.TopePeticion))
		montar(v1)
	})

	r.NotFound(func(w http.ResponseWriter, r *http.Request) { Fallar(w, r, ErrNoEncontrado) })
	r.MethodNotAllowed(func(w http.ResponseWriter, r *http.Request) {
		Fallar(w, r, ErrMetodoNoPermitido)
	})

	// OpenTelemetry por fuera de todo: la traza cubre también el middleware.
	// Sin exportador configurado, el costo es despreciable.
	return otelhttp.NewHandler(r, "hexal-api",
		// El nombre definitivo (con el patrón de ruta) lo pone `registro`.
		otelhttp.WithSpanNameFormatter(func(_ string, r *http.Request) string { return r.Method }),
		otelhttp.WithFilter(func(r *http.Request) bool {
			return r.URL.Path != "/healthz" && r.URL.Path != "/readyz"
		}),
	)
}
