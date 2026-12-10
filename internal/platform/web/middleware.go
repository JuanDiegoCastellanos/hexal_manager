package web

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"regexp"
	"runtime/debug"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"go.opentelemetry.io/otel/trace"
)

type claveContexto int

const claveRequestID claveContexto = iota

// RequestID devuelve el identificador de la petición en curso.
func RequestID(ctx context.Context) string {
	id, _ := ctx.Value(claveRequestID).(string)
	return id
}

var idValido = regexp.MustCompile(`^[A-Za-z0-9._-]{8,64}$`)

// requestID acepta el X-Request-ID entrante solo si tiene forma sana (así se
// puede seguir una petición desde Cloudflare/Caddy) y si no, genera uno. Nunca
// se copia al log un valor arbitrario del cliente.
func requestID(siguiente http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := r.Header.Get("X-Request-ID")
		if !idValido.MatchString(id) {
			var b [16]byte
			_, _ = rand.Read(b[:])
			id = hex.EncodeToString(b[:])
		}
		w.Header().Set("X-Request-ID", id)
		siguiente.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), claveRequestID, id)))
	})
}

// ipCliente deja en r.RemoteAddr la IP real del cliente, sin puerto.
//
// Sin proxy de confianza se usa la IP de la conexión y se ignoran los
// encabezados. Con proxy (producción: Cloudflare → túnel → Caddy) se lee solo
// X-Real-IP, que Caddy reescribe siempre con CF-Connecting-IP. Reemplaza a
// middleware.RealIP de chi, que cree a X-Forwarded-For de quien sea.
func ipCliente(confiarProxy bool) func(http.Handler) http.Handler {
	return func(siguiente http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ip := r.RemoteAddr
			if h, _, err := net.SplitHostPort(ip); err == nil {
				ip = h
			}
			if confiarProxy {
				if v := net.ParseIP(strings.TrimSpace(r.Header.Get("X-Real-IP"))); v != nil {
					ip = v.String()
				}
			}
			r.RemoteAddr = ip
			siguiente.ServeHTTP(w, r)
		})
	}
}

// registro deja una línea JSON por petición. Se registra el patrón de ruta
// (/v1/unidades/{id}), no la URL: las URLs pueden llevar datos personales y
// el patrón agrupa bien en los tableros.
func registro(siguiente http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		inicio := time.Now()
		ww := middleware.NewWrapResponseWriter(w, r.ProtoMajor)
		siguiente.ServeHTTP(ww, r)

		ruta := ""
		if rc := chi.RouteContext(r.Context()); rc != nil {
			ruta = rc.RoutePattern()
		}
		if ruta == "" {
			ruta = "sin-ruta"
		}
		trace.SpanFromContext(r.Context()).SetName(r.Method + " " + ruta)

		nivel := slog.LevelInfo
		switch {
		case ww.Status() >= 500:
			nivel = slog.LevelError
		case r.URL.Path == "/healthz" || r.URL.Path == "/readyz":
			nivel = slog.LevelDebug // los chequeos de salud no inundan los logs
		}
		slog.Log(r.Context(), nivel, "peticion",
			"metodo", r.Method,
			"ruta", ruta,
			"estado", ww.Status(),
			"bytes", ww.BytesWritten(),
			"ms", time.Since(inicio).Milliseconds(),
			"requestId", RequestID(r.Context()),
			"ip", r.RemoteAddr,
		)
	})
}

// recuperar convierte un panic en un 500 con el formato de siempre, y registra
// la pila. http.ErrAbortHandler se respeta: es la forma estándar de cortar.
func recuperar(siguiente http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() { //nolint:contextcheck // el contexto de la petición llega por r, a propósito
			if p := recover(); p != nil {
				if err, ok := p.(error); ok && errors.Is(err, http.ErrAbortHandler) {
					panic(p)
				}
				slog.ErrorContext(r.Context(), "panic", "valor", fmt.Sprint(p), "pila", string(debug.Stack()))
				Fallar(w, r, fmt.Errorf("panic: %v", p))
			}
		}()
		siguiente.ServeHTTP(w, r)
	})
}

// cabecerasSeguras: la API solo devuelve JSON, así que la política es la más
// cerrada posible. HSTS solo si el sitio público es HTTPS.
func cabecerasSeguras(hsts bool) func(http.Handler) http.Handler {
	return func(siguiente http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			h := w.Header()
			h.Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'; base-uri 'none'")
			h.Set("X-Content-Type-Options", "nosniff")
			h.Set("X-Frame-Options", "DENY")
			h.Set("Referrer-Policy", "no-referrer")
			h.Set("Cross-Origin-Opener-Policy", "same-origin")
			h.Set("Cross-Origin-Resource-Policy", "same-site")
			h.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=(), payment=()")
			// Lo que devuelve la API es privado por defecto. Quien quiera caché, la pide.
			h.Set("Cache-Control", "no-store")
			if hsts {
				h.Set("Strict-Transport-Security", "max-age=63072000; includeSubDomains; preload")
			}
			siguiente.ServeHTTP(w, r)
		})
	}
}

// cors permite solo los orígenes de la lista, con credenciales (cookies de
// sesión). Un origen fuera de la lista no recibe cabeceras CORS y el navegador
// bloquea la respuesta.
func cors(origenes []string) func(http.Handler) http.Handler {
	permitido := make(map[string]bool, len(origenes))
	for _, o := range origenes {
		permitido[o] = true
	}
	return func(siguiente http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Add("Vary", "Origin")
			origen := r.Header.Get("Origin")
			ok := origen != "" && permitido[origen]
			if ok {
				w.Header().Set("Access-Control-Allow-Origin", origen)
				w.Header().Set("Access-Control-Allow-Credentials", "true")
				w.Header().Set("Access-Control-Expose-Headers", "X-Request-ID")
			}
			if r.Method == http.MethodOptions && r.Header.Get("Access-Control-Request-Method") != "" {
				if ok {
					w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE")
					w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization, Idempotency-Key, X-CSRF-Token, X-Request-ID")
					w.Header().Set("Access-Control-Max-Age", "600")
				}
				w.WriteHeader(http.StatusNoContent)
				return
			}
			siguiente.ServeHTTP(w, r)
		})
	}
}

// limitarCuerpo corta cuerpos más grandes que el máximo. Las subidas de
// archivos no pasan por aquí: van directo a S3 con URLs prefirmadas.
func limitarCuerpo(maximo int64) func(http.Handler) http.Handler {
	return func(siguiente http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.ContentLength > maximo {
				Fallar(w, r, &http.MaxBytesError{Limit: maximo})
				return
			}
			r.Body = http.MaxBytesReader(w, r.Body, maximo)
			siguiente.ServeHTTP(w, r)
		})
	}
}

// tope pone un plazo a cada petición: las consultas a la base heredan el
// contexto y se cancelan al vencer.
func tope(d time.Duration) func(http.Handler) http.Handler {
	return func(siguiente http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx, cancelar := context.WithTimeout(r.Context(), d)
			defer cancelar()
			siguiente.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}
