package server

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/clodoaldomarques/balances-api/internal/adapters/inbound/http/accounts"
	"github.com/stretchr/testify/assert"
)

func TestServerRequiresTenant(t *testing.T) {
	s := New(accounts.New(nil), nil)

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/accounts", strings.NewReader(`{}`))
	s.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusUnauthorized, rec.Code)
}

func TestServerRejectsBodyTenantMismatch(t *testing.T) {
	s := New(accounts.New(nil), nil)

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/accounts/entries", strings.NewReader(`{"org_id":"TN-2"}`))
	req.Header.Set("x-tenant", "TN-1")
	s.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusForbidden, rec.Code)
}

func TestServerRejectsPathTenantMismatch(t *testing.T) {
	s := New(accounts.New(nil), nil)

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPut, "/accounts/TN-2/ACC-1/limits", strings.NewReader(`{}`))
	req.Header.Set("x-tenant", "TN-1")
	s.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusForbidden, rec.Code)
}

func TestServerHealthSkipsAuth(t *testing.T) {
	s := New(accounts.New(nil), nil)

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	s.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusOK, rec.Code)
}
