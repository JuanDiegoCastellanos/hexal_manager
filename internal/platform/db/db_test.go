package db

import (
	"context"
	"os"
	"testing"
	"time"
)

// Pruebas de integración: necesitan un Postgres real con los roles creados.
// En local: `make infra` y `make test`. En CI: el servicio postgres del job.
func urls(t *testing.T) (app, dueno string) {
	t.Helper()
	app, dueno = os.Getenv("HEXAL_TEST_DATABASE_URL"), os.Getenv("HEXAL_TEST_DATABASE_URL_MIGRACIONES")
	if app == "" || dueno == "" {
		t.Skip("sin HEXAL_TEST_DATABASE_URL(_MIGRACIONES): se omite la integración con Postgres")
	}
	return app, dueno
}

// Cada migración debe poder subir, bajar y volver a subir. Un Down roto se
// descubre aquí y no a las 3 a. m. durante un rollback.
func TestMigracionesSonReversibles(t *testing.T) {
	_, dueno := urls(t)
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()

	if err := Migrar(ctx, dueno); err != nil {
		t.Fatalf("subir: %v", err)
	}
	if err := Revertir(ctx, dueno); err != nil {
		t.Fatalf("bajar: %v", err)
	}
	if err := Migrar(ctx, dueno); err != nil {
		t.Fatalf("subir de nuevo: %v", err)
	}
}

func TestElRolDeLaAppNoTienePrivilegios(t *testing.T) {
	app, dueno := urls(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	if err := Migrar(ctx, dueno); err != nil {
		t.Fatalf("migrar: %v", err)
	}
	pool, err := Abrir(ctx, app, Opciones{MaxConexiones: 2, TopeConsulta: 5 * time.Second})
	if err != nil {
		t.Fatalf("abrir: %v", err)
	}
	defer pool.Close()

	var super, bypass bool
	if err := pool.QueryRow(ctx,
		"SELECT rolsuper, rolbypassrls FROM pg_roles WHERE rolname = current_user").Scan(&super, &bypass); err != nil {
		t.Fatal(err)
	}
	if super || bypass {
		t.Fatalf("hexal_app no debe ser superusuario (%v) ni saltarse RLS (%v)", super, bypass)
	}

	if _, err := pool.Exec(ctx, "CREATE TABLE intruso (id int)"); err == nil {
		_, _ = pool.Exec(ctx, "DROP TABLE intruso")
		t.Fatal("hexal_app no debería poder crear tablas")
	}

	var tope string
	if err := pool.QueryRow(ctx, "SHOW statement_timeout").Scan(&tope); err != nil {
		t.Fatal(err)
	}
	if tope != "5s" {
		t.Fatalf("statement_timeout = %q, se esperaba 5s", tope)
	}
}
