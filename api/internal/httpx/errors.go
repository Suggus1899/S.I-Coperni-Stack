package httpx

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"

	"copernico-api/internal/platform/filetypes"
	pgplatform "copernico-api/internal/platform/pg"
	"copernico-api/internal/platform/storage"
)

// Detail represents a field-level validation error matching the Express API format.
type Detail struct {
	Path    string `json:"path,omitempty"`
	Message string `json:"message"`
}

// AppError represents a structured HTTP error returned to API clients.
type AppError struct {
	Status  int
	Code    string
	Message string
	Details []Detail
}

func (e *AppError) Error() string { return e.Message }

// NewError creates a new AppError.
func NewError(status int, code, message string, details ...Detail) *AppError {
	return &AppError{Status: status, Code: code, Message: message, Details: details}
}

// ValidationError returns a 422 VALIDATION_ERROR response.
func ValidationError(details ...Detail) *AppError {
	return NewError(http.StatusUnprocessableEntity, "VALIDATION_ERROR", "Los datos enviados no son válidos.", details...)
}

// WriteJSON writes a JSON response with the given status code.
func WriteJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(payload); err != nil {
		slog.Warn("no se pudo escribir respuesta JSON", "error", err)
	}
}

// WriteData writes `{ "success": true, "data": data }`.
func WriteData(w http.ResponseWriter, status int, data any) {
	WriteJSON(w, status, map[string]any{"success": true, "data": data})
}

// WriteError maps known errors to `{ "success": false, "error": { code, message, details? } }`.
func WriteError(w http.ResponseWriter, r *http.Request, err error, isProduction bool) {
	appErr := MapError(err)
	if appErr.Status >= 500 {
		if isProduction {
			slog.Error("server error", "method", r.Method, "path", r.URL.Path, "error", err.Error())
		} else {
			slog.Error("server error", "method", r.Method, "path", r.URL.Path, "error", err)
		}
	}
	body := map[string]any{
		"code":    appErr.Code,
		"message": appErr.Message,
	}
	if len(appErr.Details) > 0 {
		body["details"] = appErr.Details
	}
	WriteJSON(w, appErr.Status, map[string]any{
		"success": false,
		"error":   body,
	})
}

// MapError normalizes domain, driver, and storage errors into AppError.
func MapError(err error) *AppError {
	var appErr *AppError
	if errors.As(err, &appErr) {
		return appErr
	}
	if errors.Is(err, storage.ErrNotConfigured) {
		return NewError(http.StatusServiceUnavailable, "STORAGE_NOT_CONFIGURED", "El almacenamiento de archivos no está configurado")
	}
	var remoteErr *storage.RemoteError
	if errors.As(err, &remoteErr) {
		msg := "Error del servicio de almacenamiento"
		if remoteErr.Status == 0 {
			msg = "No se pudo contactar con el servicio de almacenamiento"
		}
		return NewError(http.StatusBadGateway, "STORAGE_ERROR", msg)
	}
	if errors.Is(err, filetypes.ErrUnsupportedType) || errors.Is(err, filetypes.ErrSignatureMismatch) {
		return NewError(http.StatusUnsupportedMediaType, "UNSUPPORTED_MEDIA_TYPE", err.Error())
	}
	if pgplatform.IsDuplicateKey(err) {
		return NewError(http.StatusConflict, "DUPLICATE", "El registro ya existe.")
	}
	return NewError(http.StatusInternalServerError, "INTERNAL_ERROR", "Error interno del servidor.")
}

// Pagination holds standard paginated metadata.
type Pagination struct {
	Page  int   `json:"page"`
	Limit int   `json:"limit"`
	Total int64 `json:"total"`
	Pages int64 `json:"pages"`
}

// NewPagination calculates pages safely.
func NewPagination(page, limit int, total int64) Pagination {
	pages := int64(0)
	if limit > 0 {
		pages = (total + int64(limit) - 1) / int64(limit)
	}
	return Pagination{Page: page, Limit: limit, Total: total, Pages: pages}
}
