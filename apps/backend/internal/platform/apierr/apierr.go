// Package apierr provides structured HTTP errors and Kubernetes error mapping.
package apierr

import (
	"errors"
	"net/http"

	k8serrors "k8s.io/apimachinery/pkg/api/errors"
)

type ErrorCode string

const (
	CodeBadRequest   ErrorCode = "BAD_REQUEST"
	CodeUnauthorized ErrorCode = "UNAUTHORIZED"
	CodeForbidden    ErrorCode = "FORBIDDEN"
	CodeNotFound     ErrorCode = "NOT_FOUND"
	CodeConflict     ErrorCode = "CONFLICT"
	CodeInternal     ErrorCode = "INTERNAL"
)

type APIError struct {
	Status  int       `json:"-"`
	Code    ErrorCode `json:"code"`
	Message string    `json:"message"`
	cause   error
}

func (e *APIError) Error() string {
	if e.cause != nil {
		return string(e.Code) + ": " + e.Message + ": " + e.cause.Error()
	}
	return string(e.Code) + ": " + e.Message
}

func (e *APIError) Unwrap() error { return e.cause }

func BadRequest(msg string) *APIError {
	return &APIError{Status: http.StatusBadRequest, Code: CodeBadRequest, Message: msg}
}

func Forbidden(msg string) *APIError {
	return &APIError{Status: http.StatusForbidden, Code: CodeForbidden, Message: msg}
}

func NotFound(msg string) *APIError {
	return &APIError{Status: http.StatusNotFound, Code: CodeNotFound, Message: msg}
}

func Conflict(msg string) *APIError {
	return &APIError{Status: http.StatusConflict, Code: CodeConflict, Message: msg}
}

func ServiceUnavailable(msg string) *APIError {
	return &APIError{Status: http.StatusServiceUnavailable, Code: CodeInternal, Message: msg}
}

func Internal(cause error) *APIError {
	return &APIError{
		Status:  http.StatusInternalServerError,
		Code:    CodeInternal,
		Message: "internal error",
		cause:   cause,
	}
}

// FromKube translates Kubernetes API errors (including CEL validation failures)
// into client-facing APIErrors.
func FromKube(err error) *APIError {
	if err == nil {
		return nil
	}
	var ae *APIError
	if errors.As(err, &ae) {
		return ae
	}
	switch {
	case k8serrors.IsNotFound(err):
		return NotFound(err.Error())
	case k8serrors.IsAlreadyExists(err), k8serrors.IsConflict(err):
		return Conflict(err.Error())
	case k8serrors.IsInvalid(err), k8serrors.IsBadRequest(err):
		return BadRequest(err.Error())
	case k8serrors.IsForbidden(err):
		return Forbidden(err.Error())
	case k8serrors.IsUnauthorized(err):
		return &APIError{Status: http.StatusUnauthorized, Code: CodeUnauthorized, Message: err.Error()}
	default:
		return Internal(err)
	}
}
