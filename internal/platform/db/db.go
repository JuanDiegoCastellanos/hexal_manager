// Package db abre el pool de Postgres y aplica las migraciones.
//
// Dos roles, a propósito:
//   - hexal_owner (DATABASE_URL_MIGRACIONES) es dueño del esquema. Solo se usa
//     al arrancar para migrar.
//   - hexal_app (DATABASE_URL) es con el que corre la API. No es dueño de
//     ninguna tabla ni tiene BYPASSRLS: Row Level Security le aplica siempre.
//     Si el código olvida filtrar por copropiedad, Postgres lo hace.
package db

import (
	"context"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	"github.com/pressly/goose/v3/lock"
)

//go:embed migraciones/*.sql
var migraciones embed.FS

// Opciones del pool.
type Opciones struct {
	MaxConexiones int32
	// TopeConsulta es el statement_timeout de cada conexión: ninguna consulta
	// puede bloquear la base más que esto, aunque el código olvide el contexto.
	TopeConsulta time.Duration
}

// Abrir devuelve un pool listo, o falla. Reintenta porque en `docker compose up`
// la API suele estar lista antes que Postgres.
func Abrir(ctx context.Context, url string, o Opciones) (*pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		return nil, errors.New("DATABASE_URL inválida") // sin %w: el error de pgx puede incluir la contraseña
	}
	cfg.MaxConns = o.MaxConexiones
	cfg.MinConns = min(2, o.MaxConexiones)
	cfg.MaxConnLifetime = time.Hour
	cfg.MaxConnLifetimeJitter = 5 * time.Minute
	cfg.MaxConnIdleTime = 10 * time.Minute
	cfg.HealthCheckPeriod = 30 * time.Second
	cfg.ConnConfig.RuntimeParams["application_name"] = "hexal-api"
	cfg.ConnConfig.RuntimeParams["timezone"] = "UTC"
	if o.TopeConsulta > 0 {
		cfg.ConnConfig.RuntimeParams["statement_timeout"] = fmt.Sprint(o.TopeConsulta.Milliseconds())
		cfg.ConnConfig.RuntimeParams["idle_in_transaction_session_timeout"] = fmt.Sprint((2 * o.TopeConsulta).Milliseconds())
	}

	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("abriendo el pool: %w", err)
	}
	if err := esperar(ctx, pool.Ping); err != nil {
		pool.Close()
		return nil, fmt.Errorf("postgres no respondió: %w", err)
	}
	return pool, nil
}

// Migrar aplica las migraciones pendientes con el rol dueño del esquema.
//
// Corre al arrancar, no en un paso aparte: así nunca hay código nuevo contra un
// esquema viejo. Un lock de sesión en Postgres garantiza que, si arrancan
// varias réplicas a la vez, solo una migre y las demás esperen.
func Migrar(ctx context.Context, url string) error {
	p, cerrar, err := proveedor(ctx, url)
	if err != nil {
		return err
	}
	defer cerrar()

	resultados, err := p.Up(ctx)
	if err != nil {
		return fmt.Errorf("aplicando migraciones: %w", err)
	}
	version, err := p.GetDBVersion(ctx)
	if err != nil {
		return fmt.Errorf("leyendo la versión del esquema: %w", err)
	}
	slog.InfoContext(ctx, "migraciones al día", "aplicadas", len(resultados), "esquema", version)
	return nil
}

// Revertir deshace todas las migraciones. Solo para pruebas: verifica que cada
// migración tenga un Down que funcione.
func Revertir(ctx context.Context, url string) error {
	p, cerrar, err := proveedor(ctx, url)
	if err != nil {
		return err
	}
	defer cerrar()
	if _, err := p.DownTo(ctx, 0); err != nil {
		return fmt.Errorf("revirtiendo migraciones: %w", err)
	}
	return nil
}

func proveedor(ctx context.Context, url string) (*goose.Provider, func(), error) {
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		return nil, nil, errors.New("DATABASE_URL_MIGRACIONES inválida")
	}
	conn := stdlib.OpenDB(*cfg.ConnConfig)
	if err := esperar(ctx, conn.PingContext); err != nil {
		_ = conn.Close()
		return nil, nil, fmt.Errorf("postgres no respondió para migrar: %w", err)
	}

	bloqueo, err := lock.NewPostgresSessionLocker()
	if err != nil {
		_ = conn.Close()
		return nil, nil, err
	}
	sub, err := fs.Sub(migraciones, "migraciones")
	if err != nil {
		_ = conn.Close()
		return nil, nil, err
	}
	p, err := goose.NewProvider(goose.DialectPostgres, conn, sub, goose.WithSessionLocker(bloqueo))
	if err != nil {
		_ = conn.Close()
		return nil, nil, fmt.Errorf("preparando migraciones: %w", err)
	}
	return p, func() { _ = conn.Close() }, nil
}

func esperar(ctx context.Context, ping func(context.Context) error) error {
	var ultimo error
	for intento := 1; intento <= 20; intento++ {
		if ultimo = ping(ctx); ultimo == nil {
			return nil
		}
		slog.InfoContext(ctx, "esperando a Postgres", "intento", intento)
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(time.Second):
		}
	}
	return ultimo
}
