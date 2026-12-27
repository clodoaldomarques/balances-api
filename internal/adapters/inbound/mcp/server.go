package mcp

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/clodoaldomarques/balances-api/internal/core/accounts/domain"
	"github.com/clodoaldomarques/balances-api/internal/core/accounts/ports"
	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/shopspring/decimal"
)

const (
	serverName    = "balances-api"
	serverVersion = "v0.1.0"
)

// New builds the MCP server that exposes read-only account operations.
//
// It is an inbound adapter: it only translates MCP calls into driving-port
// calls and delegates every business decision to the injected use case, just
// like the HTTP adapter does.
func New(uc ports.AccountsUseCase) *mcpsdk.Server {
	s := mcpsdk.NewServer(&mcpsdk.Implementation{
		Name:        serverName,
		Title:       "Balances API",
		Description: "Read-only access to balance accounts.",
		Version:     serverVersion,
	}, nil)

	h := &handler{uc: uc}
	closedWorld := false

	mcpsdk.AddTool(s, &mcpsdk.Tool{
		Name:  "get_account",
		Title: "Get account",
		Description: "Retrieves one balance account by its UUID identifier and organization. " +
			"Read-only: it never changes balances, limits or status. " +
			"Use it before suggesting any financial operation.",
		Annotations: &mcpsdk.ToolAnnotations{
			Title:         "Get account",
			ReadOnlyHint:  true,
			OpenWorldHint: &closedWorld,
		},
	}, h.getAccount)

	return s
}

// HTTPHandler exposes the MCP server over the Streamable HTTP transport.
// Stateless mode means any replica can answer any request, so the deployment
// needs no session affinity in Kubernetes.
func HTTPHandler(s *mcpsdk.Server) http.Handler {
	return mcpsdk.NewStreamableHTTPHandler(
		func(*http.Request) *mcpsdk.Server { return s },
		&mcpsdk.StreamableHTTPOptions{Stateless: true},
	)
}

type handler struct {
	uc ports.AccountsUseCase
}

// getAccountInput keeps org_id as an explicit argument for the pilot. In a
// production deployment the organization must come from the authenticated
// principal carried by the request, never from the model's arguments.
type getAccountInput struct {
	AccountID string `json:"account_id" jsonschema:"canonical UUID account identifier"`
	OrgID     string `json:"org_id" jsonschema:"organization that owns the account"`
}

type getAccountOutput struct {
	AccountID string            `json:"account_id" jsonschema:"canonical UUID account identifier"`
	OrgID     string            `json:"org_id" jsonschema:"organization that owns the account"`
	ProgramID int64             `json:"program_id" jsonschema:"program that owns the account"`
	Status    string            `json:"status" jsonschema:"account status: active, only_credit, only_debit or inactive"`
	Version   int64             `json:"version" jsonschema:"optimistic concurrency version"`
	Limits    map[string]string `json:"limits" jsonschema:"limit name to amount, as a decimal string"`
	Balances  map[string]string `json:"balances" jsonschema:"balance name to amount, as a decimal string"`
	CreatedAt string            `json:"created_at" jsonschema:"creation timestamp in RFC3339"`
	UpdatedAt string            `json:"updated_at" jsonschema:"last update timestamp in RFC3339"`
}

func (h *handler) getAccount(ctx context.Context, _ *mcpsdk.CallToolRequest, in getAccountInput) (*mcpsdk.CallToolResult, getAccountOutput, error) {
	accountID, err := domain.ParseAccountID(in.AccountID)
	if err != nil {
		return nil, getAccountOutput{}, err
	}
	if in.OrgID == "" {
		return nil, getAccountOutput{}, fmt.Errorf("org_id is required")
	}

	acc, err := h.uc.GetAccount(ctx, accountID, in.OrgID)
	if err != nil {
		return nil, getAccountOutput{}, fmt.Errorf("could not retrieve account: %w", err)
	}

	return nil, toOutput(acc), nil
}

func toOutput(acc domain.Account) getAccountOutput {
	return getAccountOutput{
		AccountID: acc.AccountID,
		OrgID:     acc.OrgID,
		ProgramID: acc.ProgramID,
		Status:    string(acc.Status),
		Version:   acc.Version,
		Limits:    decimalMap(acc.Limits),
		Balances:  decimalMap(acc.Balances),
		CreatedAt: formatTime(acc.CreatedAt),
		UpdatedAt: formatTime(acc.UpdatedAt),
	}
}

func decimalMap(values map[string]decimal.Decimal) map[string]string {
	out := make(map[string]string, len(values))
	for name, value := range values {
		out[name] = value.String()
	}
	return out
}

func formatTime(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.UTC().Format(time.RFC3339)
}
