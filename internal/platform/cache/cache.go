// Package cache conecta con Valkey (el fork libre de Redis).
//
// Aquí van datos que se pueden perder sin romper nada: sesiones calientes,
// contadores de límite de peticiones y llaves de idempotencia de corta vida.
// La verdad siempre vive en Postgres.
package cache

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/valkey-io/valkey-go"
)

// Abrir conecta con Valkey a partir de una URL redis:// o rediss://.
// Reintenta porque en `docker compose up` la API puede arrancar antes.
func Abrir(ctx context.Context, url string) (valkey.Client, error) {
	opciones, err := valkey.ParseURL(url)
	if err != nil {
		return nil, errors.New("VALKEY_URL inválida") // sin %w: puede incluir la contraseña
	}
	opciones.ClientName = "hexal-api"
	opciones.ConnWriteTimeout = 3 * time.Second

	var ultimo error
	for intento := 1; intento <= 20; intento++ {
		cliente, err := valkey.NewClient(opciones)
		if err == nil {
			return cliente, nil
		}
		ultimo = err
		slog.InfoContext(ctx, "esperando a Valkey", "intento", intento)
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(time.Second):
		}
	}
	return nil, fmt.Errorf("valkey no respondió: %w", ultimo)
}

// Ping comprueba que Valkey responde. Lo usa /readyz.
func Ping(ctx context.Context, c valkey.Client) error {
	return c.Do(ctx, c.B().Ping().Build()).Error()
}
