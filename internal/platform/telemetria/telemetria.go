// Package telemetria configura los logs estructurados y las trazas OpenTelemetry.
//
// Logs: JSON por stdout (Docker los recoge; Loki o lo que sea los lee).
// Trazas: solo si existe OTEL_EXPORTER_OTLP_ENDPOINT. Sin él no se envía nada y
// el costo es cero; así el desarrollo local no necesita un colector.
package telemetria

import (
	"context"
	"errors"
	"log/slog"
	"os"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	semconv "go.opentelemetry.io/otel/semconv/v1.26.0"
	"go.opentelemetry.io/otel/trace"
)

// Logs instala un logger JSON como predeterminado. Cada línea lleva el
// trace_id cuando hay una traza activa, para saltar del log a la traza.
func Logs(nivel, entorno, version string) {
	var n slog.Level
	_ = n.UnmarshalText([]byte(nivel)) // ya validado en config
	base := slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: n})
	slog.SetDefault(slog.New(conTraza{base}).With("servicio", "hexal-api", "entorno", entorno, "version", version))
}

// Trazas arranca el exportador OTLP si está configurado. Devuelve la función
// para vaciar y cerrar el exportador al apagar.
func Trazas(ctx context.Context, entorno, version string) (func(context.Context) error, error) {
	otel.SetTextMapPropagator(propagation.NewCompositeTextMapPropagator(propagation.TraceContext{}, propagation.Baggage{}))

	if os.Getenv("OTEL_EXPORTER_OTLP_ENDPOINT") == "" && os.Getenv("OTEL_EXPORTER_OTLP_TRACES_ENDPOINT") == "" {
		return func(context.Context) error { return nil }, nil
	}

	exportador, err := otlptracehttp.New(ctx)
	if err != nil {
		return nil, err
	}
	recurso, err := resource.Merge(resource.Default(), resource.NewWithAttributes(semconv.SchemaURL,
		semconv.ServiceName("hexal-api"),
		semconv.ServiceVersion(version),
		semconv.DeploymentEnvironment(entorno),
	))
	if err != nil && !errors.Is(err, resource.ErrSchemaURLConflict) {
		return nil, err
	}
	proveedor := sdktrace.NewTracerProvider(
		sdktrace.WithBatcher(exportador),
		sdktrace.WithResource(recurso),
		// Respeta la decisión del que llama; si no hay, muestrea el 20 %.
		sdktrace.WithSampler(sdktrace.ParentBased(sdktrace.TraceIDRatioBased(0.2))),
	)
	otel.SetTracerProvider(proveedor)
	slog.InfoContext(ctx, "trazas OpenTelemetry activas")
	return proveedor.Shutdown, nil
}

type conTraza struct{ slog.Handler }

func (h conTraza) Handle(ctx context.Context, r slog.Record) error {
	if sc := trace.SpanContextFromContext(ctx); sc.IsValid() {
		r.AddAttrs(slog.String("trace_id", sc.TraceID().String()), slog.String("span_id", sc.SpanID().String()))
	}
	return h.Handler.Handle(ctx, r)
}

func (h conTraza) WithAttrs(a []slog.Attr) slog.Handler { return conTraza{h.Handler.WithAttrs(a)} }
func (h conTraza) WithGroup(n string) slog.Handler      { return conTraza{h.Handler.WithGroup(n)} }
