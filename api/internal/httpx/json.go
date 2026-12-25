package httpx

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
)

const DefaultMaxJSONBytes int64 = 200 * 1024

// DecodeJSON reads a bounded JSON body into dst, rejecting invalid JSON and oversized payloads.
// allowEmpty permits an empty body without error (equivalent to `{}`).
func DecodeJSON(w http.ResponseWriter, r *http.Request, dst any, maxBytes int64, allowEmpty bool) error {
	if maxBytes <= 0 {
		maxBytes = DefaultMaxJSONBytes
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxBytes)
	dec := json.NewDecoder(r.Body)
	if err := dec.Decode(dst); err != nil {
		if errors.Is(err, io.EOF) && allowEmpty {
			return nil
		}
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			return NewError(http.StatusRequestEntityTooLarge, "PAYLOAD_TOO_LARGE", "La petición es demasiado grande.")
		}
		return NewError(http.StatusBadRequest, "INVALID_JSON", "El cuerpo de la petición no es JSON válido.")
	}
	var trailing any
	if err := dec.Decode(&trailing); err != io.EOF {
		return NewError(http.StatusBadRequest, "INVALID_JSON", "El cuerpo de la petición no es JSON válido.")
	}
	return nil
}
