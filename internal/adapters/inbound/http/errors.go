package httpadapter

import (
	"net/http"

	"github.com/labstack/echo/v4"
)

const (
	// CodeInvalidRequest identifies a malformed transport value.
	CodeInvalidRequest = "ERR0001"
	// CodeValidation identifies a missing or semantically invalid value.
	CodeValidation = "ERR0002"
	// CodeInternal identifies an unexpected server-side failure.
	CodeInternal = "ERR0003"
	// CodeUnauthorized identifies a missing trusted tenant.
	CodeUnauthorized = "ERR0004"
	// CodeForbidden identifies a tenant that does not own the resource.
	CodeForbidden = "ERR0005"
	// CodeNotFound identifies an unknown route or resource.
	CodeNotFound = "ERR0006"
)

// ErrorResponse preserves the HTTP error envelope of the pre-hexagonal API.
type ErrorResponse struct {
	Code  string `json:"code"`
	Error string `json:"error"`
}

// WriteBadRequest maps handled adapter and use-case errors to HTTP 400.
func WriteBadRequest(c echo.Context, code string, err error) error {
	return write(c, http.StatusBadRequest, code, err)
}

// WriteNotFound is the HTTP 404 branch of the mapper. No current domain error
// reaches it; the contract is kept here so inbound adapters share one mapping.
func WriteNotFound(c echo.Context, code string, err error) error {
	return write(c, http.StatusNotFound, code, err)
}

// WriteError writes the standard envelope for an explicit status.
func WriteError(c echo.Context, status int, code, message string) error {
	return c.JSON(status, ErrorResponse{Code: code, Error: message})
}

// WriteInternalError hides implementation details from the client. The cause
// must be logged by the adapter before calling this helper.
func WriteInternalError(c echo.Context, code string) error {
	return c.JSON(http.StatusInternalServerError, ErrorResponse{
		Code:  code,
		Error: "internal server error",
	})
}

// CodeForStatus maps an HTTP status to the stable error code used by clients.
func CodeForStatus(status int) string {
	switch status {
	case http.StatusBadRequest:
		return CodeValidation
	case http.StatusUnauthorized:
		return CodeUnauthorized
	case http.StatusForbidden:
		return CodeForbidden
	case http.StatusNotFound, http.StatusMethodNotAllowed:
		return CodeNotFound
	default:
		return CodeInternal
	}
}

func write(c echo.Context, status int, code string, err error) error {
	return c.JSON(status, ErrorResponse{Code: code, Error: err.Error()})
}
