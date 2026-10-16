package response

import (
	"encoding/json"
	"net/http"
)

// Envelope is the standard API JSON wrapper for all Invostar REST responses.
type Envelope struct {
	Success bool        `json:"success"`
	Data    interface{} `json:"data,omitempty"`
	Meta    *Meta       `json:"meta,omitempty"`
	Error   *ErrorItem  `json:"error,omitempty"`
}

// Meta provides pagination or query metadata.
type Meta struct {
	Page       int   `json:"page,omitempty"`
	PerPage    int   `json:"per_page,omitempty"`
	Total      int64 `json:"total,omitempty"`
	TotalPages int   `json:"total_pages,omitempty"`
}

// ErrorItem holds structured error details.
type ErrorItem struct {
	Code    string      `json:"code"`
	Message string      `json:"message"`
	Details interface{} `json:"details,omitempty"`
}

// JSON writes a successful JSON response with HTTP status code.
func JSON(w http.ResponseWriter, statusCode int, data interface{}) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(statusCode)
	_ = json.NewEncoder(w).Encode(Envelope{
		Success: true,
		Data:    data,
	})
}

// JSONWithMeta writes a successful paginated JSON response with metadata.
func JSONWithMeta(w http.ResponseWriter, statusCode int, data interface{}, meta *Meta) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(statusCode)
	_ = json.NewEncoder(w).Encode(Envelope{
		Success: true,
		Data:    data,
		Meta:    meta,
	})
}

// Error writes a structured error JSON response.
func Error(w http.ResponseWriter, statusCode int, code string, message string, details ...interface{}) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(statusCode)

	var errDetails interface{}
	if len(details) > 0 {
		errDetails = details[0]
	}

	_ = json.NewEncoder(w).Encode(Envelope{
		Success: false,
		Error: &ErrorItem{
			Code:    code,
			Message: message,
			Details: errDetails,
		},
	})
}

// ValidationError is a convenience helper for HTTP 422 Unprocessable Entity form validations.
func ValidationError(w http.ResponseWriter, fieldErrors map[string]string) {
	Error(w, http.StatusUnprocessableEntity, "VALIDATION_FAILED", "Request validation failed", fieldErrors)
}

