package mcp_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	mcpadapter "github.com/clodoaldomarques/balances-api/internal/adapters/inbound/mcp"
	"github.com/clodoaldomarques/balances-api/internal/core/accounts/domain"
	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const testAccountID = "00000000-0000-4000-8000-000000000001"

func TestGetAccountTool(t *testing.T) {
	created := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	uc := &fakeUseCase{
		account: domain.Account{
			AccountID: testAccountID,
			OrgID:     "TN-12345678",
			ProgramID: 401,
			Limits: map[string]decimal.Decimal{
				domain.MaxLimit:       decimal.NewFromInt(100),
				domain.TotalLimit:     decimal.NewFromInt(100),
				domain.OverdraftLimit: decimal.NewFromInt(50),
			},
			Balances: map[string]decimal.Decimal{
				domain.Available: decimal.NewFromInt(100),
				domain.Savings:   decimal.NewFromInt(100),
				domain.Blocked:   decimal.NewFromInt(100),
			},
			CreatedAt: created,
			UpdatedAt: created,
			Status:    domain.Active,
			Version:   1,
		},
	}
	session := connect(t, uc)

	result, err := session.CallTool(context.Background(), &mcpsdk.CallToolParams{
		Name:      "get_account",
		Arguments: map[string]any{"account_id": testAccountID, "org_id": "TN-12345678"},
	})

	require.NoError(t, err)
	require.False(t, result.IsError)

	raw, err := json.Marshal(result.StructuredContent)
	require.NoError(t, err)
	assert.JSONEq(t, `{
		"account_id": "00000000-0000-4000-8000-000000000001",
		"org_id": "TN-12345678",
		"program_id": 401,
		"status": "active",
		"version": 1,
		"limits": {"max_limit": "100", "total_limit": "100", "overdraft_limit": "50"},
		"balances": {"available": "100", "savings": "100", "blocked": "100"},
		"created_at": "2026-01-02T03:04:05Z",
		"updated_at": "2026-01-02T03:04:05Z"
	}`, string(raw))

	assert.Equal(t, testAccountID, uc.requestedAccountID)
	assert.Equal(t, "TN-12345678", uc.requestedOrgID)
}

func TestGetAccountToolNormalizesUppercaseAccountID(t *testing.T) {
	uc := &fakeUseCase{account: domain.Account{AccountID: "6f1c3a52-9d1e-4f0b-8a5c-2b7e4c1d9f30", OrgID: "org", Status: domain.Active}}
	session := connect(t, uc)

	result, err := session.CallTool(context.Background(), &mcpsdk.CallToolParams{
		Name:      "get_account",
		Arguments: map[string]any{"account_id": "6F1C3A52-9D1E-4F0B-8A5C-2B7E4C1D9F30", "org_id": "org"},
	})

	require.NoError(t, err)
	require.False(t, result.IsError)
	assert.Equal(t, "6f1c3a52-9d1e-4f0b-8a5c-2b7e4c1d9f30", uc.requestedAccountID)
}

func TestGetAccountToolReportsUseCaseError(t *testing.T) {
	uc := &fakeUseCase{err: errors.New("account not found")}
	session := connect(t, uc)

	result, err := session.CallTool(context.Background(), &mcpsdk.CallToolParams{
		Name:      "get_account",
		Arguments: map[string]any{"account_id": testAccountID, "org_id": "org"},
	})

	require.NoError(t, err)
	assert.True(t, result.IsError)
	require.NotEmpty(t, result.Content)
}

func TestGetAccountToolValidatesInputBeforeCallingUseCase(t *testing.T) {
	tests := []struct {
		name string
		args map[string]any
	}{
		{name: "malformed", args: map[string]any{"account_id": "abc", "org_id": "org"}},
		{name: "numeric string", args: map[string]any{"account_id": "123", "org_id": "org"}},
		{name: "numeric json", args: map[string]any{"account_id": 123, "org_id": "org"}},
		{name: "nil uuid", args: map[string]any{"account_id": "00000000-0000-0000-0000-000000000000", "org_id": "org"}},
		{name: "missing", args: map[string]any{"org_id": "org"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			uc := &fakeUseCase{}
			session := connect(t, uc)

			result, err := session.CallTool(context.Background(), &mcpsdk.CallToolParams{
				Name:      "get_account",
				Arguments: tt.args,
			})

			require.NoError(t, err)
			assert.True(t, result.IsError)
			assert.Zero(t, uc.calls)
		})
	}
}

func connect(t *testing.T, uc *fakeUseCase) *mcpsdk.ClientSession {
	t.Helper()

	server := mcpadapter.New(uc)
	clientTransport, serverTransport := mcpsdk.NewInMemoryTransports()

	serverSession, err := server.Connect(context.Background(), serverTransport, nil)
	require.NoError(t, err)
	t.Cleanup(func() { _ = serverSession.Close() })

	client := mcpsdk.NewClient(&mcpsdk.Implementation{Name: "test-client", Version: "v0.0.1"}, nil)
	session, err := client.Connect(context.Background(), clientTransport, nil)
	require.NoError(t, err)
	t.Cleanup(func() { _ = session.Close() })

	return session
}

type fakeUseCase struct {
	account            domain.Account
	err                error
	calls              int
	requestedAccountID string
	requestedOrgID     string
}

func (f *fakeUseCase) GetAccount(ctx context.Context, accountID string, orgID string) (domain.Account, error) {
	f.calls++
	f.requestedAccountID = accountID
	f.requestedOrgID = orgID
	if f.err != nil {
		return domain.Account{}, f.err
	}
	return f.account, nil
}

func (f *fakeUseCase) CreateNewAccount(ctx context.Context, a domain.Account) (domain.Account, error) {
	return domain.Account{}, errors.New("not implemented by fake")
}

func (f *fakeUseCase) UpdateAccountLimits(ctx context.Context, accountID string, orgID string, limits map[string]decimal.Decimal) (domain.Account, error) {
	return domain.Account{}, errors.New("not implemented by fake")
}

func (f *fakeUseCase) UpdateAccountStatus(ctx context.Context, accountID string, orgID string, status domain.Status) (domain.Account, error) {
	return domain.Account{}, errors.New("not implemented by fake")
}

func (f *fakeUseCase) ProcessEntry(ctx context.Context, e domain.Entry) (domain.Account, error) {
	return domain.Account{}, errors.New("not implemented by fake")
}
