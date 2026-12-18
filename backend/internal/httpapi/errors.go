package httpapi

import (
	"encoding/json"
	"net/http"
	"strconv"

	"github.com/s7-project/mockinterview-initial/backend/internal/service"
)

// Every error response uses one envelope:
//
//	{"error": {"code": "not_found", "message": "Interview not found"}}
//
// with an optional "details" array for field-level validation errors.
type errorBody struct {
	Error errorDetail `json:"error"`
}

type errorDetail struct {
	Code    string       `json:"code"`
	Message string       `json:"message"`
	Details []FieldError `json:"details,omitempty"`
}

// FieldError points at a request field that failed validation.
type FieldError struct {
	Field   string `json:"field"`
	Message string `json:"message"`
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if v != nil {
		_ = json.NewEncoder(w).Encode(v)
	}
}

func writeError(w http.ResponseWriter, status int, code, message string, details ...FieldError) {
	writeJSON(w, status, errorBody{Error: errorDetail{Code: code, Message: message, Details: details}})
}

// respondServiceError maps a service error to its HTTP representation and
// reports whether it handled the error (unexpected errors are not handled).
func respondServiceError(w http.ResponseWriter, err error) bool {
	svcErr, ok := service.AsError(err)
	if !ok {
		return false
	}
	var (
		status int
		code   = string(svcErr.Kind)
	)
	switch svcErr.Kind {
	case service.KindValidation:
		status = http.StatusUnprocessableEntity
	case service.KindUnauthorized:
		status = http.StatusUnauthorized
	case service.KindNotFound:
		status = http.StatusNotFound
	case service.KindConflict:
		status = http.StatusConflict
	case service.KindUnsupportedMedia:
		status = http.StatusUnsupportedMediaType
	case service.KindPayloadTooLarge:
		status = http.StatusRequestEntityTooLarge
	case service.KindNotImplemented:
		status = http.StatusNotImplemented
	case service.KindMLEngine:
		status = http.StatusBadGateway
	default:
		status = http.StatusInternalServerError
		code = "internal_error"
	}
	if status == http.StatusUnauthorized {
		w.Header().Set("WWW-Authenticate", "Bearer")
	}
	writeError(w, status, code, svcErr.Message)
	return true
}

// decodeJSON reads a JSON request body into dst with a 1 MiB cap.
func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) error {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	dec := json.NewDecoder(r.Body)
	if err := dec.Decode(dst); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", "The request body must be valid JSON")
		return err
	}
	return nil
}

// pathID extracts and validates an {id} path segment.
func pathID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeError(w, http.StatusBadRequest, "bad_request", "Invalid interview id")
		return 0, false
	}
	return id, true
}
