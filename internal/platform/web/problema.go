package web

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
)

// Errores de dominio que todo módulo puede devolver. web.Fallar los traduce a
// HTTP; los módulos nunca escriben códigos de estado a mano.
var (
	ErrNoEncontrado      = errors.New("no encontrado")
	ErrNoAutenticado     = errors.New("no autenticado")
	ErrProhibido         = errors.New("prohibido")
	ErrConflicto         = errors.New("conflicto")
	ErrDemasiadas        = errors.New("demasiadas peticiones")
	ErrMetodoNoPermitido = errors.New("método no permitido")
	ErrCuerpoInvalido    = errors.New("cuerpo inválido")
)

// Problema es la respuesta de error estándar (RFC 9457, application/problem+json).
type Problema struct {
	Tipo      string          `json:"type"`
	Titulo    string          `json:"title"`
	Estado    int             `json:"status"`
	Detalle   string          `json:"detail,omitempty"`
	Instancia string          `json:"instance,omitempty"`
	RequestID string          `json:"requestId,omitempty"`
	Campos    []CampoInvalido `json:"errors,omitempty"`
}

// CampoInvalido describe un error de validación de un campo.
type CampoInvalido struct {
	Campo   string `json:"field"`
	Mensaje string `json:"message"`
}

// ErrValidacion lleva los campos inválidos de una petición. Es 422.
type ErrValidacion struct{ Campos []CampoInvalido }

func (e *ErrValidacion) Error() string { return "validación fallida" }

// Fallar responde un error como Problema. Los errores desconocidos son 500, se
// registran completos y al cliente solo le llega un mensaje genérico con el
// requestId: nunca se filtran detalles internos.
func Fallar(w http.ResponseWriter, r *http.Request, err error) {
	p := Problema{Instancia: r.URL.Path, RequestID: RequestID(r.Context())}

	var validacion *ErrValidacion
	var demasiadoGrande *http.MaxBytesError
	switch {
	case errors.As(err, &validacion):
		p.Estado, p.Titulo, p.Campos = http.StatusUnprocessableEntity, "Datos inválidos", validacion.Campos
	case errors.As(err, &demasiadoGrande):
		p.Estado, p.Titulo = http.StatusRequestEntityTooLarge, "El cuerpo es demasiado grande"
	case errors.Is(err, ErrCuerpoInvalido):
		p.Estado, p.Titulo, p.Detalle = http.StatusBadRequest, "Petición mal formada", err.Error()
	case errors.Is(err, ErrNoEncontrado):
		p.Estado, p.Titulo = http.StatusNotFound, "No encontrado"
	case errors.Is(err, ErrNoAutenticado):
		p.Estado, p.Titulo = http.StatusUnauthorized, "Se requiere iniciar sesión"
	case errors.Is(err, ErrProhibido):
		p.Estado, p.Titulo = http.StatusForbidden, "No tienes permiso para esta acción"
	case errors.Is(err, ErrConflicto):
		p.Estado, p.Titulo, p.Detalle = http.StatusConflict, "Conflicto", err.Error()
	case errors.Is(err, ErrMetodoNoPermitido):
		p.Estado, p.Titulo = http.StatusMethodNotAllowed, "Método no permitido"
	case errors.Is(err, ErrDemasiadas):
		p.Estado, p.Titulo = http.StatusTooManyRequests, "Demasiadas peticiones, intenta más tarde"
	default:
		p.Estado, p.Titulo = http.StatusInternalServerError, "Error interno"
		p.Detalle = "Ocurrió un error inesperado. Si persiste, comparte el requestId con soporte."
		slog.ErrorContext(r.Context(), "error no controlado", "error", err, "ruta", r.URL.Path, "requestId", p.RequestID)
	}
	p.Tipo = "https://manager.hexalsoft.com/errores/" + slugEstado(p.Estado)

	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(p.Estado)
	_ = json.NewEncoder(w).Encode(p)
}

// Responder escribe JSON con el código dado.
func Responder(w http.ResponseWriter, codigo int, cuerpo any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(codigo)
	if cuerpo != nil {
		_ = json.NewEncoder(w).Encode(cuerpo)
	}
}

// Leer decodifica un cuerpo JSON de forma estricta: rechaza campos
// desconocidos y basura después del objeto. El tamaño ya lo limita el
// middleware limitarCuerpo.
func Leer(r *http.Request, destino any) error {
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(destino); err != nil {
		var demasiadoGrande *http.MaxBytesError
		if errors.As(err, &demasiadoGrande) {
			return err
		}
		return errors.Join(ErrCuerpoInvalido, err)
	}
	if dec.More() {
		return errors.Join(ErrCuerpoInvalido, errors.New("hay datos después del objeto JSON"))
	}
	return nil
}

func slugEstado(estado int) string {
	switch estado {
	case 400:
		return "peticion-mal-formada"
	case 401:
		return "no-autenticado"
	case 403:
		return "prohibido"
	case 404:
		return "no-encontrado"
	case 409:
		return "conflicto"
	case 405:
		return "metodo-no-permitido"
	case 413:
		return "cuerpo-demasiado-grande"
	case 422:
		return "validacion"
	case 429:
		return "demasiadas-peticiones"
	default:
		return "interno"
	}
}
