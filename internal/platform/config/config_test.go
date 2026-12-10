package config

import (
	"strings"
	"testing"
	"time"
)

// limpiar aísla cada prueba de las variables del entorno de desarrollo.
func limpiar(t *testing.T) {
	t.Helper()
	for _, k := range []string{
		"ENTORNO", "PUERTO", "NIVEL_LOG", "DATABASE_URL", "DATABASE_URL_MIGRACIONES", "VALKEY_URL",
		"URL_PUBLICA", "ORIGENES_CORS", "CONFIAR_PROXY", "TOPE_PETICION", "MAX_CUERPO_BYTES", "DB_MAX_CONEXIONES",
	} {
		t.Setenv(k, "")
	}
}

func entornoValido(t *testing.T) {
	t.Helper()
	limpiar(t)
	t.Setenv("DATABASE_URL", "postgres://hexal_app:x@localhost/hexal")
	t.Setenv("DATABASE_URL_MIGRACIONES", "postgres://hexal_owner:x@localhost/hexal")
	t.Setenv("VALKEY_URL", "redis://:x@localhost:6379/0")
}

func TestCargarConValoresPorDefecto(t *testing.T) {
	entornoValido(t)

	c, err := Cargar()
	if err != nil {
		t.Fatalf("no debería fallar: %v", err)
	}
	if c.Entorno != Dev || c.Puerto != "8080" || c.TopePeticion != 15*time.Second || c.MaxCuerpo != 1<<20 {
		t.Fatalf("valores por defecto inesperados: %+v", c)
	}
	if c.CookiesSeguras() {
		t.Fatal("en http://localhost las cookies no deben exigir HTTPS")
	}
}

func TestCargarReportaTodosLosErroresJuntos(t *testing.T) {
	limpiar(t)
	t.Setenv("ENTORNO", "produccion")
	t.Setenv("PUERTO", "ochenta")

	_, err := Cargar()
	if err == nil {
		t.Fatal("debería fallar")
	}
	for _, esperado := range []string{"ENTORNO", "PUERTO", "DATABASE_URL", "DATABASE_URL_MIGRACIONES", "VALKEY_URL"} {
		if !strings.Contains(err.Error(), esperado) {
			t.Errorf("el error no menciona %s: %v", esperado, err)
		}
	}
}

func TestMismoRolParaAppYMigracionesSeRechaza(t *testing.T) {
	entornoValido(t)
	t.Setenv("DATABASE_URL_MIGRACIONES", "postgres://hexal_app:x@localhost/hexal")

	if _, err := Cargar(); err == nil || !strings.Contains(err.Error(), "roles distintos") {
		t.Fatalf("debería exigir roles distintos, llegó: %v", err)
	}
}

func TestCORSComodinSeRechaza(t *testing.T) {
	entornoValido(t)
	t.Setenv("ORIGENES_CORS", "*")

	if _, err := Cargar(); err == nil {
		t.Fatal("'*' en CORS debería fallar")
	}
}

func TestProduccionExigeHTTPSYNoDebug(t *testing.T) {
	entornoValido(t)
	t.Setenv("ENTORNO", Prod)
	t.Setenv("URL_PUBLICA", "http://manager.hexalsoft.com")
	t.Setenv("ORIGENES_CORS", "http://manager.hexalsoft.com")
	t.Setenv("NIVEL_LOG", "debug")

	_, err := Cargar()
	if err == nil {
		t.Fatal("debería fallar en prod con http y debug")
	}
	for _, esperado := range []string{"URL_PUBLICA debe ser https", "ORIGENES_CORS debe ser https", "NIVEL_LOG=debug"} {
		if !strings.Contains(err.Error(), esperado) {
			t.Errorf("falta %q en: %v", esperado, err)
		}
	}
}

func TestProduccionValida(t *testing.T) {
	entornoValido(t)
	t.Setenv("ENTORNO", Prod)
	t.Setenv("URL_PUBLICA", "https://manager.hexalsoft.com/")
	t.Setenv("ORIGENES_CORS", "https://manager.hexalsoft.com/, https://app.hexalsoft.com")

	c, err := Cargar()
	if err != nil {
		t.Fatalf("no debería fallar: %v", err)
	}
	if c.URLPublica != "https://manager.hexalsoft.com" || !c.CookiesSeguras() {
		t.Fatalf("URL pública mal normalizada: %q", c.URLPublica)
	}
	if len(c.OrigenesCORS) != 2 || c.OrigenesCORS[0] != "https://manager.hexalsoft.com" {
		t.Fatalf("orígenes mal normalizados: %v", c.OrigenesCORS)
	}
}

func TestValoresMalFormados(t *testing.T) {
	entornoValido(t)
	t.Setenv("CONFIAR_PROXY", "quizas")
	t.Setenv("TOPE_PETICION", "-5s")
	t.Setenv("DB_MAX_CONEXIONES", "1")
	t.Setenv("MAX_CUERPO_BYTES", "diez")

	_, err := Cargar()
	if err == nil {
		t.Fatal("debería fallar")
	}
	for _, esperado := range []string{"CONFIAR_PROXY", "TOPE_PETICION", "DB_MAX_CONEXIONES", "MAX_CUERPO_BYTES"} {
		if !strings.Contains(err.Error(), esperado) {
			t.Errorf("el error no menciona %s: %v", esperado, err)
		}
	}
}
