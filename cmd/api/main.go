// Comando api: el único punto de entrada del servidor. Aquí se cablea todo y en
// ningún otro sitio: leer este archivo debe bastar para saber de qué partes
// consta el servicio.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/JuanDiegoCastellanos/hexal_manager/internal/platform/cache"
	"github.com/JuanDiegoCastellanos/hexal_manager/internal/platform/config"
	"github.com/JuanDiegoCastellanos/hexal_manager/internal/platform/db"
	"github.com/JuanDiegoCastellanos/hexal_manager/internal/platform/telemetria"
	"github.com/JuanDiegoCastellanos/hexal_manager/internal/platform/web"
)

var version = "dev" // se inyecta en el build con -ldflags

func main() {
	// `api salud` lo usa el HEALTHCHECK de Docker: la imagen distroless no
	// tiene curl ni shell.
	if len(os.Args) > 1 && os.Args[1] == "salud" {
		os.Exit(comprobarSalud())
	}
	if err := correr(); err != nil {
		slog.Error("el servicio no pudo arrancar", "error", err)
		os.Exit(1)
	}
}

func correr() error {
	cfg, err := config.Cargar()
	if err != nil {
		return err
	}
	telemetria.Logs(cfg.NivelLog, cfg.Entorno, version)
	slog.Info("arrancando", "puerto", cfg.Puerto)

	// Se cancela con Ctrl+C o con el SIGTERM que manda Docker al parar.
	ctx, parar := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer parar()

	cerrarTrazas, err := telemetria.Trazas(ctx, cfg.Entorno, version)
	if err != nil {
		return err
	}

	if err := db.Migrar(ctx, cfg.URLMigraciones); err != nil {
		return err
	}
	pool, err := db.Abrir(ctx, cfg.URLBaseDatos, db.Opciones{
		MaxConexiones: cfg.MaxConexiones,
		TopeConsulta:  cfg.TopePeticion,
	})
	if err != nil {
		return err
	}
	defer pool.Close()

	valkey, err := cache.Abrir(ctx, cfg.URLValkey)
	if err != nil {
		return err
	}
	defer valkey.Close()

	servidor := &http.Server{
		Addr: ":" + cfg.Puerto,
		Handler: web.Router(web.Opciones{
			Version:      version,
			OrigenesCORS: cfg.OrigenesCORS,
			ConfiarProxy: cfg.ConfiarProxy,
			HSTS:         cfg.CookiesSeguras(),
			TopePeticion: cfg.TopePeticion,
			MaxCuerpo:    cfg.MaxCuerpo,
			Dependencias: []web.Dependencia{
				{Nombre: "postgres", Verificar: pool.Ping},
				{Nombre: "valkey", Verificar: func(ctx context.Context) error { return cache.Ping(ctx, valkey) }},
			},
		}, func(v1 chi.Router) {
			// Aquí cada módulo monta sus rutas (fase 1 en adelante).
			_ = v1
		}),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      cfg.TopePeticion + 5*time.Second,
		IdleTimeout:       120 * time.Second,
		MaxHeaderBytes:    64 << 10,
		ErrorLog:          slog.NewLogLogger(slog.Default().Handler(), slog.LevelWarn),
	}

	fallo := make(chan error, 1)
	go func() {
		slog.Info("escuchando", "puerto", cfg.Puerto)
		if err := servidor.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			fallo <- err
		}
	}()

	select {
	case err := <-fallo:
		return err
	case <-ctx.Done():
	}

	// Apagado ordenado: se deja terminar lo que está en curso. Cortar en seco
	// puede dejar un pago a medio registrar.
	slog.Info("apagando")
	cierre, cancelar := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancelar()
	return errors.Join(servidor.Shutdown(cierre), cerrarTrazas(cierre))
}

func comprobarSalud() int {
	puerto := 8080
	if v := os.Getenv("PUERTO"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > 65535 {
			return 1
		}
		puerto = n
	}
	ctx, cancelar := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancelar()
	// Siempre 127.0.0.1 y un puerto numérico validado: no hay destino controlable.
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, fmt.Sprintf("http://127.0.0.1:%d/healthz", puerto), nil) //nolint:gosec // G704: destino fijo en localhost
	if err != nil {
		return 1
	}
	res, err := http.DefaultClient.Do(req) //nolint:gosec // G704: destino fijo en localhost
	if err != nil {
		return 1
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return 1
	}
	return 0
}
