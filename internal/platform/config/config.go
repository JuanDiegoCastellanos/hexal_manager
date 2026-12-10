// Package config lee la configuración del entorno y la valida al arrancar.
//
// Una sola forma de configurar: variables de entorno. En desarrollo las pone
// el Makefile; en producción, el compose de hexal-infra. Si falta algo, el
// servicio no arranca: un servicio a medio configurar que responde 500 es peor
// que uno que no arranca.
package config

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

// Entornos válidos.
const (
	Dev     = "dev"
	Staging = "staging"
	Prod    = "prod"
)

type Config struct {
	Entorno string
	Puerto  string
	// NivelLog: debug | info | warn | error.
	NivelLog string

	// URLBaseDatos conecta con el rol de la aplicación (hexal_app): sin dueño
	// de tablas y sin BYPASSRLS, así Row Level Security aplica de verdad.
	URLBaseDatos string
	// URLMigraciones conecta con el rol dueño del esquema. Solo se usa al
	// arrancar para aplicar migraciones.
	URLMigraciones string
	MaxConexiones  int32

	URLValkey string

	// URLPublica es donde vive la web. Decide si las cookies exigen HTTPS.
	URLPublica   string
	OrigenesCORS []string
	// ConfiarProxy: tomar la IP del cliente de X-Real-IP, que fija Caddy con
	// la IP que entrega Cloudflare. Activarlo con la API expuesta directamente
	// deja falsificar la IP y saltarse los límites de intentos.
	ConfiarProxy bool

	// TopePeticion corta cualquier petición que tarde más.
	TopePeticion time.Duration
	// MaxCuerpo es el tamaño máximo de un cuerpo JSON, en bytes.
	MaxCuerpo int64
}

// Cargar lee y valida. Devuelve todos los errores juntos, no solo el primero.
func Cargar() (Config, error) {
	var errs []error
	c := Config{
		Entorno:        valor("ENTORNO", Dev),
		Puerto:         valor("PUERTO", "8080"),
		NivelLog:       valor("NIVEL_LOG", "info"),
		URLBaseDatos:   valor("DATABASE_URL", ""),
		URLMigraciones: valor("DATABASE_URL_MIGRACIONES", ""),
		URLValkey:      valor("VALKEY_URL", ""),
		URLPublica:     strings.TrimRight(valor("URL_PUBLICA", "http://localhost:3000"), "/"),
		OrigenesCORS:   lista("ORIGENES_CORS", "http://localhost:3000"),
		ConfiarProxy:   booleano("CONFIAR_PROXY", false, &errs),
		TopePeticion:   duracion("TOPE_PETICION", 15*time.Second, &errs),
		MaxCuerpo:      int64(entero("MAX_CUERPO_BYTES", 1<<20, &errs)),
		MaxConexiones:  int32(entero("DB_MAX_CONEXIONES", 10, &errs)), //nolint:gosec // validado abajo
	}

	switch c.Entorno {
	case Dev, Staging, Prod:
	default:
		errs = append(errs, fmt.Errorf("ENTORNO debe ser dev, staging o prod; llegó %q", c.Entorno))
	}
	switch c.NivelLog {
	case "debug", "info", "warn", "error":
	default:
		errs = append(errs, fmt.Errorf("NIVEL_LOG debe ser debug, info, warn o error; llegó %q", c.NivelLog))
	}
	if _, err := strconv.Atoi(c.Puerto); err != nil {
		errs = append(errs, fmt.Errorf("PUERTO no es un número: %q", c.Puerto))
	}
	if c.URLBaseDatos == "" {
		errs = append(errs, errors.New("falta DATABASE_URL"))
	}
	if c.URLMigraciones == "" {
		errs = append(errs, errors.New("falta DATABASE_URL_MIGRACIONES"))
	}
	if c.URLBaseDatos != "" && c.URLBaseDatos == c.URLMigraciones {
		errs = append(errs, errors.New("DATABASE_URL y DATABASE_URL_MIGRACIONES deben usar roles distintos (app sin privilegios vs. dueño del esquema)"))
	}
	if c.URLValkey == "" {
		errs = append(errs, errors.New("falta VALKEY_URL"))
	}
	if c.MaxConexiones < 2 || c.MaxConexiones > 200 {
		errs = append(errs, fmt.Errorf("DB_MAX_CONEXIONES debe estar entre 2 y 200; llegó %d", c.MaxConexiones))
	}
	if c.MaxCuerpo < 1024 {
		errs = append(errs, fmt.Errorf("MAX_CUERPO_BYTES debe ser al menos 1024; llegó %d", c.MaxCuerpo))
	}
	if _, err := url.ParseRequestURI(c.URLPublica); err != nil {
		errs = append(errs, fmt.Errorf("URL_PUBLICA inválida: %w", err))
	}
	for _, o := range c.OrigenesCORS {
		if o == "*" {
			errs = append(errs, errors.New("ORIGENES_CORS no admite '*': las cookies de sesión viajan con credenciales"))
		}
	}

	// Fuera de desarrollo no se aceptan atajos inseguros.
	if c.Entorno != Dev {
		if !strings.HasPrefix(c.URLPublica, "https://") {
			errs = append(errs, errors.New("URL_PUBLICA debe ser https fuera de desarrollo"))
		}
		for _, o := range c.OrigenesCORS {
			if !strings.HasPrefix(o, "https://") {
				errs = append(errs, fmt.Errorf("ORIGENES_CORS debe ser https fuera de desarrollo; llegó %q", o))
			}
		}
		if c.NivelLog == "debug" {
			errs = append(errs, errors.New("NIVEL_LOG=debug no se permite fuera de desarrollo: puede registrar datos personales"))
		}
	}

	return c, errors.Join(errs...)
}

func (c Config) EsDesarrollo() bool { return c.Entorno == Dev }

// CookiesSeguras: las cookies solo viajan por HTTPS si la web es HTTPS.
func (c Config) CookiesSeguras() bool { return strings.HasPrefix(c.URLPublica, "https://") }

func valor(clave, porDefecto string) string {
	if v := strings.TrimSpace(os.Getenv(clave)); v != "" {
		return v
	}
	return porDefecto
}

func lista(clave, porDefecto string) []string {
	partes := strings.Split(valor(clave, porDefecto), ",")
	limpias := make([]string, 0, len(partes))
	for _, p := range partes {
		if p = strings.TrimRight(strings.TrimSpace(p), "/"); p != "" {
			limpias = append(limpias, p)
		}
	}
	return limpias
}

func booleano(clave string, porDefecto bool, errs *[]error) bool {
	v := valor(clave, "")
	if v == "" {
		return porDefecto
	}
	b, err := strconv.ParseBool(v)
	if err != nil {
		*errs = append(*errs, fmt.Errorf("%s debe ser true o false; llegó %q", clave, v))
	}
	return b
}

func entero(clave string, porDefecto int, errs *[]error) int {
	v := valor(clave, "")
	if v == "" {
		return porDefecto
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		*errs = append(*errs, fmt.Errorf("%s no es un número; llegó %q", clave, v))
	}
	return n
}

func duracion(clave string, porDefecto time.Duration, errs *[]error) time.Duration {
	v := valor(clave, "")
	if v == "" {
		return porDefecto
	}
	d, err := time.ParseDuration(v)
	if err != nil || d <= 0 {
		*errs = append(*errs, fmt.Errorf("%s debe ser una duración positiva (ej. 15s); llegó %q", clave, v))
	}
	return d
}
