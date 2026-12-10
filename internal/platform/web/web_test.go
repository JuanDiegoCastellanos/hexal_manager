package web

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
)

func routerDePrueba(t *testing.T, deps []Dependencia, montar func(chi.Router)) http.Handler {
	t.Helper()
	if montar == nil {
		montar = func(chi.Router) {}
	}
	return Router(Opciones{
		Version:      "prueba",
		OrigenesCORS: []string{"https://manager.hexalsoft.com"},
		HSTS:         true,
		TopePeticion: time.Second,
		MaxCuerpo:    64,
		Dependencias: deps,
	}, montar)
}

func pedir(h http.Handler, metodo, ruta string, cuerpo string, cabeceras map[string]string) *httptest.ResponseRecorder {
	r := httptest.NewRequestWithContext(context.Background(), metodo, ruta, strings.NewReader(cuerpo))
	for k, v := range cabeceras {
		r.Header.Set(k, v)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func leerProblema(t *testing.T, w *httptest.ResponseRecorder) Problema {
	t.Helper()
	if ct := w.Header().Get("Content-Type"); ct != "application/problem+json" {
		t.Fatalf("Content-Type = %q, se esperaba application/problem+json", ct)
	}
	var p Problema
	if err := json.NewDecoder(w.Body).Decode(&p); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestHealthzNoDependeDeNada(t *testing.T) {
	caida := Dependencia{Nombre: "postgres", Verificar: func(context.Context) error { return errors.New("caída") }}
	w := pedir(routerDePrueba(t, []Dependencia{caida}, nil), http.MethodGet, "/healthz", "", nil)
	if w.Code != http.StatusOK {
		t.Fatalf("healthz = %d, debe ser 200 aunque la base esté caída", w.Code)
	}
}

func TestReadyz(t *testing.T) {
	ok := Dependencia{Nombre: "valkey", Verificar: func(context.Context) error { return nil }}
	caida := Dependencia{Nombre: "postgres", Verificar: func(context.Context) error { return errors.New("contraseña=secreta") }}

	w := pedir(routerDePrueba(t, []Dependencia{ok}, nil), http.MethodGet, "/readyz", "", nil)
	if w.Code != http.StatusOK {
		t.Fatalf("readyz sano = %d", w.Code)
	}

	w = pedir(routerDePrueba(t, []Dependencia{ok, caida}, nil), http.MethodGet, "/readyz", "", nil)
	if w.Code != http.StatusServiceUnavailable {
		t.Fatalf("readyz con postgres caído = %d, se esperaba 503", w.Code)
	}
	if strings.Contains(w.Body.String(), "secreta") {
		t.Fatal("readyz filtró el error interno al cliente")
	}
	var cuerpo struct{ Dependencias map[string]string }
	_ = json.NewDecoder(w.Body).Decode(&cuerpo)
	if cuerpo.Dependencias["postgres"] != "caido" || cuerpo.Dependencias["valkey"] != "ok" {
		t.Fatalf("estados inesperados: %v", cuerpo.Dependencias)
	}
}

func TestCabecerasDeSeguridad(t *testing.T) {
	w := pedir(routerDePrueba(t, nil, nil), http.MethodGet, "/healthz", "", nil)
	for cabecera, esperado := range map[string]string{
		"X-Content-Type-Options":    "nosniff",
		"X-Frame-Options":           "DENY",
		"Cache-Control":             "no-store",
		"Referrer-Policy":           "no-referrer",
		"Strict-Transport-Security": "max-age=63072000; includeSubDomains; preload",
	} {
		if v := w.Header().Get(cabecera); v != esperado {
			t.Errorf("%s = %q, se esperaba %q", cabecera, v, esperado)
		}
	}
	if !strings.Contains(w.Header().Get("Content-Security-Policy"), "default-src 'none'") {
		t.Error("falta CSP restrictiva")
	}
}

func TestRequestID(t *testing.T) {
	h := routerDePrueba(t, nil, nil)

	w := pedir(h, http.MethodGet, "/healthz", "", map[string]string{"X-Request-ID": "cf-abc12345"})
	if w.Header().Get("X-Request-ID") != "cf-abc12345" {
		t.Fatal("debe respetar un X-Request-ID bien formado")
	}

	w = pedir(h, http.MethodGet, "/healthz", "", map[string]string{"X-Request-ID": "<script>alert(1)</script>"})
	if id := w.Header().Get("X-Request-ID"); len(id) != 32 || strings.Contains(id, "<") {
		t.Fatalf("debe reemplazar un X-Request-ID malicioso, quedó %q", id)
	}
}

func TestCORS(t *testing.T) {
	h := routerDePrueba(t, nil, nil)

	w := pedir(h, http.MethodOptions, "/v1/lo-que-sea", "", map[string]string{
		"Origin": "https://manager.hexalsoft.com", "Access-Control-Request-Method": "POST",
	})
	if w.Code != http.StatusNoContent || w.Header().Get("Access-Control-Allow-Origin") != "https://manager.hexalsoft.com" {
		t.Fatalf("preflight permitido: %d %v", w.Code, w.Header())
	}
	if w.Header().Get("Access-Control-Allow-Credentials") != "true" {
		t.Fatal("faltan credenciales en CORS")
	}

	w = pedir(h, http.MethodOptions, "/v1/lo-que-sea", "", map[string]string{
		"Origin": "https://malicioso.example", "Access-Control-Request-Method": "POST",
	})
	if w.Header().Get("Access-Control-Allow-Origin") != "" || w.Header().Get("Access-Control-Allow-Methods") != "" {
		t.Fatal("un origen ajeno no debe recibir cabeceras CORS")
	}
}

func TestNoEncontradoYMetodoNoPermitido(t *testing.T) {
	h := routerDePrueba(t, nil, func(v1 chi.Router) {
		v1.Get("/eco", func(w http.ResponseWriter, _ *http.Request) { Responder(w, http.StatusOK, nil) })
	})

	if p := leerProblema(t, pedir(h, http.MethodGet, "/no-existe", "", nil)); p.Estado != http.StatusNotFound || p.RequestID == "" {
		t.Fatalf("404 inesperado: %+v", p)
	}
	if p := leerProblema(t, pedir(h, http.MethodDelete, "/v1/eco", "", nil)); p.Estado != http.StatusMethodNotAllowed {
		t.Fatalf("405 inesperado: %+v", p)
	}
}

func TestPanicSeConvierteEn500SinFiltrarDetalles(t *testing.T) {
	h := routerDePrueba(t, nil, func(v1 chi.Router) {
		v1.Get("/explota", func(http.ResponseWriter, *http.Request) { panic("clave de la base: hunter2") })
	})
	w := pedir(h, http.MethodGet, "/v1/explota", "", nil)
	p := leerProblema(t, w)
	if p.Estado != http.StatusInternalServerError {
		t.Fatalf("estado = %d", p.Estado)
	}
	if strings.Contains(w.Body.String(), "hunter2") {
		t.Fatal("el 500 filtró el detalle del panic")
	}
}

func TestLimiteDeCuerpoYLecturaEstricta(t *testing.T) {
	type entrada struct {
		Nombre string `json:"nombre"`
	}
	h := routerDePrueba(t, nil, func(v1 chi.Router) {
		v1.Post("/eco", func(w http.ResponseWriter, r *http.Request) {
			var e entrada
			if err := Leer(r, &e); err != nil {
				Fallar(w, r, err)
				return
			}
			Responder(w, http.StatusOK, e)
		})
	})

	casos := []struct {
		nombre, cuerpo string
		estado         int
	}{
		{"válido", `{"nombre":"Torre A"}`, http.StatusOK},
		{"campo desconocido", `{"nombre":"A","admin":true}`, http.StatusBadRequest},
		{"basura al final", `{"nombre":"A"}{"nombre":"B"}`, http.StatusBadRequest},
		{"JSON roto", `{"nombre":`, http.StatusBadRequest},
		{"demasiado grande", `{"nombre":"` + strings.Repeat("x", 100) + `"}`, http.StatusRequestEntityTooLarge},
	}
	for _, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			w := pedir(h, http.MethodPost, "/v1/eco", c.cuerpo, map[string]string{"Content-Type": "application/json"})
			if w.Code != c.estado {
				t.Fatalf("estado = %d, se esperaba %d: %s", w.Code, c.estado, w.Body.String())
			}
		})
	}
}

// El límite de cuerpo no puede depender de que existan rutas: chi ignora los
// middlewares de un subrouter vacío (lo destapó la prueba E2E del 10-dic-2026).
func TestLimiteDeCuerpoAplicaAunqueNoHayaRutas(t *testing.T) {
	h := routerDePrueba(t, nil, nil) // /v1 sin rutas
	grande := strings.Repeat("x", 100)
	for _, ruta := range []string{"/v1/no-existe", "/no-existe", "/healthz"} {
		t.Run(ruta, func(t *testing.T) {
			w := pedir(h, http.MethodPost, ruta, grande, map[string]string{"Content-Type": "application/json"})
			if w.Code != http.StatusRequestEntityTooLarge {
				t.Fatalf("estado = %d, se esperaba 413", w.Code)
			}
		})
	}
}

func TestTopeCancelaElContexto(t *testing.T) {
	h := Router(Opciones{TopePeticion: 20 * time.Millisecond, MaxCuerpo: 1024}, func(v1 chi.Router) {
		v1.Get("/lento", func(w http.ResponseWriter, r *http.Request) {
			select {
			case <-r.Context().Done():
				Responder(w, http.StatusGatewayTimeout, nil)
			case <-time.After(time.Second):
				Responder(w, http.StatusOK, nil)
			}
		})
	})
	if w := pedir(h, http.MethodGet, "/v1/lento", "", nil); w.Code != http.StatusGatewayTimeout {
		t.Fatalf("el tope no canceló el contexto: %d", w.Code)
	}
}

func TestErrorDeValidacion(t *testing.T) {
	r := httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/v1/unidades", nil)
	w := httptest.NewRecorder()
	Fallar(w, r, &ErrValidacion{Campos: []CampoInvalido{{Campo: "coeficiente", Mensaje: "debe ser mayor que 0"}}})

	p := leerProblema(t, w)
	if p.Estado != http.StatusUnprocessableEntity || len(p.Campos) != 1 || p.Campos[0].Campo != "coeficiente" {
		t.Fatalf("problema inesperado: %+v", p)
	}
}

func TestIPClienteSoloConfiaEnElProxySiSeLeDice(t *testing.T) {
	var vista string
	capturar := http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { vista = r.RemoteAddr })

	r := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/", nil)
	r.RemoteAddr = "10.0.0.5:51234"
	r.Header.Set("X-Real-IP", "1.2.3.4")

	ipCliente(false)(capturar).ServeHTTP(httptest.NewRecorder(), r.Clone(context.Background()))
	if vista != "10.0.0.5" {
		t.Fatalf("sin proxy de confianza debe usar la conexión, usó %q", vista)
	}

	ipCliente(true)(capturar).ServeHTTP(httptest.NewRecorder(), r.Clone(context.Background()))
	if vista != "1.2.3.4" {
		t.Fatalf("con proxy debe usar X-Real-IP, usó %q", vista)
	}

	r.Header.Set("X-Real-IP", "no-es-ip")
	ipCliente(true)(capturar).ServeHTTP(httptest.NewRecorder(), r.Clone(context.Background()))
	if vista != "10.0.0.5" {
		t.Fatalf("una X-Real-IP inválida debe ignorarse, usó %q", vista)
	}
}
