package accounts_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/clodoaldomarques/balances-api/internal/adapters/inbound/http/accounts"
	"github.com/clodoaldomarques/balances-api/internal/adapters/inbound/http/server"
	"github.com/clodoaldomarques/balances-api/internal/core/accounts/domain"
	"github.com/labstack/echo/v4"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const testAccountID = "00000000-0000-4000-8000-000000000001"

const validAccountBody = `{
	"account_id": "00000000-0000-4000-8000-000000000001",
	"org_id": "TN-12345678",
	"program_id": 401,
	"limits": {"max_limit": 100, "total_limit": 100, "overdraft_limit": 10},
	"balances": {"available": 100, "savings": 0, "blocked": 0}
}`

const validEntryBody = `{
	"correlation_id": "6f1c3a52-9d1e-4f0b-8a5c-2b7e4c1d9f30",
	"processing_code": "101",
	"account_id": "00000000-0000-4000-8000-000000000001",
	"org_id": "TN-12345678",
	"impacts": [{"balance": "available", "operation": "DEBIT", "amount": 10, "rules": ["consider_available_balance"]}]
}`

func TestCreateNewAccountUsesInjectedUseCase(t *testing.T) {
	tests := []struct {
		name       string
		useCaseErr error
		wantStatus int
		wantBody   string
	}{
		{
			name:       "returns created account",
			wantStatus: http.StatusCreated,
			wantBody:   `{"account_id":"00000000-0000-4000-8000-000000000001","org_id":"TN-12345678","program_id":401,"created_at":"0001-01-01T00:00:00Z","updated_at":"0001-01-01T00:00:00Z","status":"active","version":1}`,
		},
		{
			name:       "maps use case error",
			useCaseErr: errors.New("boom"),
			wantStatus: http.StatusBadRequest,
			wantBody:   `{"code":"ERR0003","error":"boom"}`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			uc := &fakeUseCase{err: tt.useCaseErr}
			s := server.New(accounts.New(uc), &fakeHealthChecker{}, nil)

			req := httptest.NewRequest(http.MethodPost, "/v1/balances/accounts", strings.NewReader(validAccountBody))
			req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
			req.Header.Set("x-tenant", "TN-12345678")
			rec := httptest.NewRecorder()

			s.ServeHTTP(rec, req)

			assert.Equal(t, tt.wantStatus, rec.Code)
			assert.Equal(t, 1, uc.createCalls)
			assert.Equal(t, testAccountID, uc.createdAccountID)
			assert.JSONEq(t, tt.wantBody, rec.Body.String())
		})
	}
}

func TestCreateNewAccountNormalizesUppercaseAccountID(t *testing.T) {
	uc := &fakeUseCase{}
	s := server.New(accounts.New(uc), &fakeHealthChecker{}, nil)

	body := strings.Replace(validAccountBody, testAccountID, "6F1C3A52-9D1E-4F0B-8A5C-2B7E4C1D9F30", 1)
	req := httptest.NewRequest(http.MethodPost, "/v1/balances/accounts", strings.NewReader(body))
	req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	req.Header.Set("x-tenant", "TN-12345678")
	rec := httptest.NewRecorder()

	s.ServeHTTP(rec, req)

	require.Equal(t, http.StatusCreated, rec.Code)
	assert.Equal(t, "6f1c3a52-9d1e-4f0b-8a5c-2b7e4c1d9f30", uc.createdAccountID)
	assert.Contains(t, rec.Body.String(), `"account_id":"6f1c3a52-9d1e-4f0b-8a5c-2b7e4c1d9f30"`)
}

func TestCreateNewAccountRejectsInvalidAccountID(t *testing.T) {
	tests := []struct {
		name string
		body string
	}{
		{name: "missing", body: `{"org_id":"TN-12345678","program_id":401,"limits":{"max_limit":100},"balances":{"available":100}}`},
		{name: "empty", body: `{"account_id":"","org_id":"TN-12345678","program_id":401,"limits":{"max_limit":100},"balances":{"available":100}}`},
		{name: "malformed", body: `{"account_id":"abc","org_id":"TN-12345678","program_id":401,"limits":{"max_limit":100},"balances":{"available":100}}`},
		{name: "numeric json", body: `{"account_id":1,"org_id":"TN-12345678","program_id":401,"limits":{"max_limit":100},"balances":{"available":100}}`},
		{name: "numeric string", body: `{"account_id":"123","org_id":"TN-12345678","program_id":401,"limits":{"max_limit":100},"balances":{"available":100}}`},
		{name: "nil uuid", body: `{"account_id":"00000000-0000-0000-0000-000000000000","org_id":"TN-12345678","program_id":401,"limits":{"max_limit":100},"balances":{"available":100}}`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			uc := &fakeUseCase{}
			s := server.New(accounts.New(uc), &fakeHealthChecker{}, nil)

			req := httptest.NewRequest(http.MethodPost, "/v1/balances/accounts", strings.NewReader(tt.body))
			req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
			req.Header.Set("x-tenant", "TN-12345678")
			rec := httptest.NewRecorder()

			s.ServeHTTP(rec, req)

			assert.Equal(t, http.StatusBadRequest, rec.Code)
			assert.JSONEq(t, `{"code":"ERR0002","error":"account_id must be a valid UUID"}`, rec.Body.String())
			assert.Zero(t, uc.createCalls)
		})
	}
}

func TestCreateNewAccountRequiresTenant(t *testing.T) {
	uc := &fakeUseCase{}
	s := server.New(accounts.New(uc), &fakeHealthChecker{}, nil)

	req := httptest.NewRequest(http.MethodPost, "/v1/balances/accounts", strings.NewReader(validAccountBody))
	req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	rec := httptest.NewRecorder()

	s.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusUnauthorized, rec.Code)
	assert.Equal(t, 0, uc.createCalls)
}

func TestUpdateAccountLimitsUsesTenantFromHeader(t *testing.T) {
	uc := &fakeUseCase{}
	s := server.New(accounts.New(uc), &fakeHealthChecker{}, nil)

	req := httptest.NewRequest(http.MethodPut, "/v1/balances/accounts/"+testAccountID+"/limits", strings.NewReader(`{"limits":{"max_limit":150}}`))
	req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	req.Header.Set("x-tenant", "TN-12345678")
	rec := httptest.NewRecorder()

	s.ServeHTTP(rec, req)

	assert.Equal(t, "TN-12345678", uc.limitsOrgID)
	assert.Equal(t, testAccountID, uc.limitsAccountID)
}

func TestUpdateAccountPathsRejectInvalidAccountID(t *testing.T) {
	for _, endpoint := range []string{"limits", "status"} {
		for _, raw := range []string{"1", "00000000-0000-0000-0000-000000000000", "not-a-uuid"} {
			t.Run(endpoint+"/"+raw, func(t *testing.T) {
				uc := &fakeUseCase{}
				s := server.New(accounts.New(uc), &fakeHealthChecker{}, nil)

				body := `{"limits":{"max_limit":150}}`
				if endpoint == "status" {
					body = `{"status":"inactive"}`
				}
				req := httptest.NewRequest(http.MethodPut, "/v1/balances/accounts/"+raw+"/"+endpoint, strings.NewReader(body))
				req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
				req.Header.Set("x-tenant", "TN-12345678")
				rec := httptest.NewRecorder()

				s.ServeHTTP(rec, req)

				assert.Equal(t, http.StatusBadRequest, rec.Code)
				assert.JSONEq(t, `{"code":"ERR0001","error":"account_id must be a valid UUID"}`, rec.Body.String())
				assert.Zero(t, uc.limitsCalls)
				assert.Zero(t, uc.statusCalls)
			})
		}
	}
}

func TestUpdateAccountStatusUsesUUIDPath(t *testing.T) {
	uc := &fakeUseCase{}
	s := server.New(accounts.New(uc), &fakeHealthChecker{}, nil)

	req := httptest.NewRequest(http.MethodPut, "/v1/balances/accounts/"+testAccountID+"/status", strings.NewReader(`{"status":"inactive"}`))
	req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	req.Header.Set("x-tenant", "TN-12345678")
	rec := httptest.NewRecorder()

	s.ServeHTTP(rec, req)

	assert.Equal(t, testAccountID, uc.statusAccountID)
}

func TestProcessEntryWithUUID(t *testing.T) {
	t.Run("returns the account with lowercase account_id", func(t *testing.T) {
		uc := &fakeUseCase{}
		s := server.New(accounts.New(uc), &fakeHealthChecker{}, nil)

		body := strings.Replace(validEntryBody, testAccountID, "6F1C3A52-9D1E-4F0B-8A5C-2B7E4C1D9F30", 1)
		req := httptest.NewRequest(http.MethodPost, "/v1/balances/accounts/entries", strings.NewReader(body))
		req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		req.Header.Set("x-tenant", "TN-12345678")
		rec := httptest.NewRecorder()

		s.ServeHTTP(rec, req)

		require.Equal(t, http.StatusOK, rec.Code)
		assert.Equal(t, "6f1c3a52-9d1e-4f0b-8a5c-2b7e4c1d9f30", uc.entryAccountID)
		assert.Contains(t, rec.Body.String(), `"account_id":"6f1c3a52-9d1e-4f0b-8a5c-2b7e4c1d9f30"`)
	})

	t.Run("rejects invalid account_id", func(t *testing.T) {
		tests := []struct {
			name string
			body string
		}{
			{name: "missing", body: `{"correlation_id":"6f1c3a52-9d1e-4f0b-8a5c-2b7e4c1d9f30","processing_code":"101","org_id":"TN-12345678","impacts":[{"balance":"available","operation":"DEBIT","amount":10}]}`},
			{name: "empty", body: `{"correlation_id":"6f1c3a52-9d1e-4f0b-8a5c-2b7e4c1d9f30","processing_code":"101","account_id":"","org_id":"TN-12345678","impacts":[{"balance":"available","operation":"DEBIT","amount":10}]}`},
			{name: "malformed", body: `{"correlation_id":"6f1c3a52-9d1e-4f0b-8a5c-2b7e4c1d9f30","processing_code":"101","account_id":"abc","org_id":"TN-12345678","impacts":[{"balance":"available","operation":"DEBIT","amount":10}]}`},
			{name: "numeric json", body: `{"correlation_id":"6f1c3a52-9d1e-4f0b-8a5c-2b7e4c1d9f30","processing_code":"101","account_id":123,"org_id":"TN-12345678","impacts":[{"balance":"available","operation":"DEBIT","amount":10}]}`},
			{name: "nil uuid", body: `{"correlation_id":"6f1c3a52-9d1e-4f0b-8a5c-2b7e4c1d9f30","processing_code":"101","account_id":"00000000-0000-0000-0000-000000000000","org_id":"TN-12345678","impacts":[{"balance":"available","operation":"DEBIT","amount":10}]}`},
		}

		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				uc := &fakeUseCase{}
				s := server.New(accounts.New(uc), &fakeHealthChecker{}, nil)

				req := httptest.NewRequest(http.MethodPost, "/v1/balances/accounts/entries", strings.NewReader(tt.body))
				req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
				req.Header.Set("x-tenant", "TN-12345678")
				rec := httptest.NewRecorder()

				s.ServeHTTP(rec, req)

				assert.Equal(t, http.StatusBadRequest, rec.Code)
				assert.JSONEq(t, `{"code":"ERR0002","error":"account_id must be a valid UUID"}`, rec.Body.String())
				assert.Zero(t, uc.entryCalls)
			})
		}
	})
}

func TestCreateNewAccountRejectsBodyTenantMismatch(t *testing.T) {
	uc := &fakeUseCase{}
	s := server.New(accounts.New(uc), &fakeHealthChecker{}, nil)

	req := httptest.NewRequest(http.MethodPost, "/v1/balances/accounts", strings.NewReader(validAccountBody))
	req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	req.Header.Set("x-tenant", "TN-OTHER")
	rec := httptest.NewRecorder()

	s.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusForbidden, rec.Code)
	assert.Equal(t, 0, uc.createCalls)
}

func TestHealthCheckConsumesInjectedChecker(t *testing.T) {
	health := &fakeHealthChecker{}
	s := server.New(accounts.New(&fakeUseCase{}), health, nil)

	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))

	assert.Equal(t, 1, health.calls)
	assert.Equal(t, http.StatusOK, rec.Code)
	assert.JSONEq(t, `{"data":"Server is up and running"}`, rec.Body.String())
}

type fakeUseCase struct {
	err              error
	createCalls      int
	createdAccountID string
	limitsCalls      int
	limitsOrgID      string
	limitsAccountID  string
	statusCalls      int
	statusAccountID  string
	entryCalls       int
	entryAccountID   string
}

func (f *fakeUseCase) GetAccount(ctx context.Context, accountID string, orgID string) (domain.Account, error) {
	return domain.Account{}, errors.New("not implemented by fake")
}

func (f *fakeUseCase) CreateNewAccount(ctx context.Context, a domain.Account) (domain.Account, error) {
	f.createCalls++
	f.createdAccountID = a.AccountID
	if f.err != nil {
		return domain.Account{}, f.err
	}
	return domain.Account{
		AccountID: a.AccountID,
		OrgID:     a.OrgID,
		ProgramID: a.ProgramID,
		Status:    domain.Active,
		Version:   1,
	}, nil
}

func (f *fakeUseCase) UpdateAccountLimits(ctx context.Context, accountID string, orgID string, limits map[string]decimal.Decimal) (domain.Account, error) {
	f.limitsCalls++
	f.limitsOrgID = orgID
	f.limitsAccountID = accountID
	return domain.Account{}, errors.New("not implemented by fake")
}

func (f *fakeUseCase) UpdateAccountStatus(ctx context.Context, accountID string, orgID string, status domain.Status) (domain.Account, error) {
	f.statusCalls++
	f.statusAccountID = accountID
	return domain.Account{}, errors.New("not implemented by fake")
}

func (f *fakeUseCase) ProcessEntry(ctx context.Context, e domain.Entry) (domain.Account, error) {
	f.entryCalls++
	f.entryAccountID = e.AccountID
	if f.err != nil {
		return domain.Account{}, f.err
	}
	return domain.Account{
		AccountID: e.AccountID,
		OrgID:     e.OrgID,
		Status:    domain.Active,
		Version:   1,
	}, nil
}

type fakeHealthChecker struct {
	calls int
	err   error
}

func (f *fakeHealthChecker) Check(ctx context.Context) error {
	f.calls++
	return f.err
}
