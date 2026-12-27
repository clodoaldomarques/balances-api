package server_test

import (
	"context"
	"net/http/httptest"
	"testing"

	"github.com/clodoaldomarques/balances-api/internal/adapters/inbound/http/accounts"
	"github.com/clodoaldomarques/balances-api/internal/adapters/inbound/http/server"
	mcpadapter "github.com/clodoaldomarques/balances-api/internal/adapters/inbound/mcp"
	"github.com/clodoaldomarques/balances-api/internal/core/accounts/domain"
	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestMCPEndpointIsMounted exercises the exact wiring used by cmd/main.go:
// the Streamable HTTP handler is mounted on the same Echo server as the REST
// API and reached by a real MCP client.
func TestMCPEndpointIsMounted(t *testing.T) {
	uc := &fakeUseCase{account: domain.Account{
		AccountID: "00000000-0000-4000-8000-000000000001",
		OrgID:     "org",
		ProgramID: 401,
		Limits:    map[string]decimal.Decimal{domain.MaxLimit: decimal.NewFromInt(100)},
		Balances:  map[string]decimal.Decimal{domain.Available: decimal.NewFromInt(10)},
		Status:    domain.Active,
		Version:   1,
	}}

	s := server.New(accounts.New(uc), fakeHealthChecker{}, nil)
	s.Mount(server.MCPPath, mcpadapter.HTTPHandler(mcpadapter.New(uc)))

	httpServer := httptest.NewServer(s)
	defer httpServer.Close()

	client := mcpsdk.NewClient(&mcpsdk.Implementation{Name: "test-client", Version: "v0.0.1"}, nil)
	session, err := client.Connect(context.Background(), &mcpsdk.StreamableClientTransport{
		Endpoint:             httpServer.URL + server.MCPPath,
		DisableStandaloneSSE: true,
	}, nil)
	require.NoError(t, err)
	defer session.Close()

	tools, err := session.ListTools(context.Background(), nil)
	require.NoError(t, err)
	require.Len(t, tools.Tools, 1)
	assert.Equal(t, "get_account", tools.Tools[0].Name)

	result, err := session.CallTool(context.Background(), &mcpsdk.CallToolParams{
		Name:      "get_account",
		Arguments: map[string]any{"account_id": "00000000-0000-4000-8000-000000000001", "org_id": "org"},
	})
	require.NoError(t, err)
	assert.False(t, result.IsError)
}

type fakeUseCase struct {
	account domain.Account
	err     error
}

func (f *fakeUseCase) GetAccount(ctx context.Context, accountID string, orgID string) (domain.Account, error) {
	if f.err != nil {
		return domain.Account{}, f.err
	}
	return f.account, nil
}

func (f *fakeUseCase) CreateNewAccount(ctx context.Context, a domain.Account) (domain.Account, error) {
	return domain.Account{}, nil
}

func (f *fakeUseCase) UpdateAccountLimits(ctx context.Context, accountID string, orgID string, limits map[string]decimal.Decimal) (domain.Account, error) {
	return domain.Account{}, nil
}

func (f *fakeUseCase) UpdateAccountStatus(ctx context.Context, accountID string, orgID string, status domain.Status) (domain.Account, error) {
	return domain.Account{}, nil
}

func (f *fakeUseCase) ProcessEntry(ctx context.Context, e domain.Entry) (domain.Account, error) {
	return domain.Account{}, nil
}

type fakeHealthChecker struct{}

func (fakeHealthChecker) Check(ctx context.Context) error {
	return nil
}
