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
	s := New(accounts.New(nil), nil, nil)

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/v1/balances/accounts", strings.NewReader(`{}`))
	s.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusUnauthorized, rec.Code)
}

func TestServerRejectsBodyTenantMismatch(t *testing.T) {
	s := New(accounts.New(nil), nil, nil)

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/v1/balances/accounts/entries", strings.NewReader(`{"org_id":"TN-2"}`))
	req.Header.Set("x-tenant", "TN-1")
	s.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusForbidden, rec.Code)
}

func TestServerUnversionedRoutesAreGone(t *testing.T) {
	s := New(accounts.New(nil), nil, nil)

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/accounts", strings.NewReader(`{}`))
	req.Header.Set("x-tenant", "TN-1")
	s.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusNotFound, rec.Code)
}

func TestServerHealthSkipsAuth(t *testing.T) {
	s := New(accounts.New(nil), nil, nil)

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	s.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusOK, rec.Code)
}
