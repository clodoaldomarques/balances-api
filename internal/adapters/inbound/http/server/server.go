package server

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	httpadapter "github.com/clodoaldomarques/balances-api/internal/adapters/inbound/http"
	"github.com/clodoaldomarques/balances-api/internal/adapters/inbound/http/accounts"
	dailyhttp "github.com/clodoaldomarques/balances-api/internal/adapters/inbound/http/daily"
	"github.com/clodoaldomarques/balances-api/internal/core/accounts/ports"
	"github.com/clodoaldomarques/core-sdk/pkg/auth"
	"github.com/clodoaldomarques/core-sdk/pkg/zap/logger"

	"github.com/go-playground/validator"
	"github.com/labstack/echo/v4"
)

type Server struct {
	http   *echo.Echo
	health ports.HealthChecker
}

func New(accountsHandler *accounts.Handler, health ports.HealthChecker, dailyHandler *dailyhttp.Handler) *Server {
	s := &Server{
		http:   echo.New(),
		health: health,
	}
	s.http.HTTPErrorHandler = s.handleError
	s.routes(accountsHandler, dailyHandler)
	return s
}

// MCPPath is the endpoint where the MCP inbound adapter is mounted.
const MCPPath = "/mcp"

// Mount registers an extra inbound adapter on the same HTTP server. It must be
// called before Start.
func (s *Server) Mount(path string, h http.Handler) {
	s.http.Any(path, echo.WrapHandler(h))
}

func (s *Server) Start(port int) error {
	return s.http.Start(fmt.Sprintf(":%d", port))
}

func (s Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.http.ServeHTTP(w, r)
}

func (s *Server) routes(accountsHandler *accounts.Handler, dailyHandler *dailyhttp.Handler) {
	s.http.Validator = &CustomValidator{validator: validator.New()}

	// logger interceptor
	s.http.Use(logger.InterceptorWithConfig(logger.InterceptorConfig{
		MaxBodySize:     5 * 1024,
		LogRequestBody:  true,
		LogResponseBody: false, // ligue só para debug
		RedactFields:    []string{"password", "token", "credit_card"},
		SkipPaths:       []string{MCPPath},
	}))

	// auth interceptor: exige o tenant injetado pelo gateway e impede acesso
	// cruzado entre tenants (orgID do path ou org_id do body diferente do
	// x-tenant).
	s.http.Use(auth.InterceptorWithConfig(auth.InterceptorConfig{
		TenantBodyField: "org_id",
		SkipPaths:       []string{"/", MCPPath},
	}))

	// health check
	s.http.GET("/", s.HealthCheck)

	// Accounts handler
	s.http.POST("/v1/balances/accounts", accountsHandler.CreateNewAccount)
	s.http.PUT("/v1/balances/accounts/:accountID/limits", accountsHandler.UpdateAccountLimits)
	s.http.PUT("/v1/balances/accounts/:accountID/status", accountsHandler.UpdateAccountStatus)
	s.http.POST("/v1/balances/accounts/entries", accountsHandler.ProcessEntry)

	// Daily balance read-model handler
	if dailyHandler != nil {
		s.http.GET("/v1/balances/daily", dailyHandler.GetDailyBalances)
	}
}

// handleError keeps the API error envelope consistent for failures produced by
// middleware (401/403) and by Echo itself (404/405).
func (s *Server) handleError(err error, c echo.Context) {
	if c.Response().Committed {
		return
	}

	status := http.StatusInternalServerError
	message := "internal server error"

	var httpErr *echo.HTTPError
	if errors.As(err, &httpErr) {
		status = httpErr.Code
		if text, ok := httpErr.Message.(string); ok && text != "" {
			message = text
		} else {
			message = http.StatusText(status)
		}
	}

	_ = httpadapter.WriteError(c, status, httpadapter.CodeForStatus(status), message)
}

func (s *Server) Shutdown(ctx context.Context) error {
	return s.http.Shutdown(ctx)
}

func (s Server) HealthCheck(c echo.Context) error {
	if s.health != nil {
		_ = s.health.Check(c.Request().Context())
	}
	return c.JSON(http.StatusOK, map[string]interface{}{
		"data": "Server is up and running",
	})
}

type CustomValidator struct {
	validator *validator.Validate
}

func (cv *CustomValidator) Validate(i interface{}) error {
	if err := cv.validator.Struct(i); err != nil {
		return err
	}
	r, ok := i.(accounts.EntityRequest)
	if !ok {
		return nil
	}
	if err := r.Validate(); err != nil {
		return err
	}
	return nil
}
