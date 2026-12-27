package accounts

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"

	httpadapter "github.com/clodoaldomarques/balances-api/internal/adapters/inbound/http"
	accounts "github.com/clodoaldomarques/balances-api/internal/core/accounts/domain"
	"github.com/clodoaldomarques/balances-api/internal/core/accounts/ports"

	"github.com/clodoaldomarques/core-sdk/pkg/auth"
	"github.com/labstack/echo/v4"
)

// Handler is the HTTP inbound adapter. It only translates transport data and
// delegates every business decision to the injected driving port.
type Handler struct {
	uc ports.AccountsUseCase
}

func New(uc ports.AccountsUseCase) *Handler {
	return &Handler{uc: uc}
}

func (h Handler) CreateNewAccount(c echo.Context) error {
	ctx := c.Request().Context()

	a := new(PostAccountRequest)
	if code, err := bindAccountRequest(c, a); err != nil {
		return httpadapter.WriteBadRequest(c, code, err)
	}

	if err := c.Validate(a); err != nil {
		return httpadapter.WriteBadRequest(c, "ERR0002", err)
	}

	accountID, err := accounts.ParseAccountID(a.AccountID)
	if err != nil {
		return httpadapter.WriteBadRequest(c, "ERR0002", err)
	}
	a.AccountID = accountID

	newAcc, err := h.uc.CreateNewAccount(ctx, a.ToEntity())
	if err != nil {
		return httpadapter.WriteBadRequest(c, "ERR0003", err)
	}

	return c.JSON(http.StatusCreated, AccountToPostAccountResponse(newAcc))
}

func (h Handler) UpdateAccountLimits(c echo.Context) error {
	ctx := c.Request().Context()

	orgID := auth.GetTenant(c, auth.DefaultTenantHeader)

	accID, err := accounts.ParseAccountID(c.Param("accountID"))
	if err != nil {
		return httpadapter.WriteBadRequest(c, "ERR0001", err)
	}

	a := new(PutAccountLimitsRequest)
	if err := c.Bind(a); err != nil {
		return httpadapter.WriteBadRequest(c, "ERR0001", err)
	}

	if err := c.Validate(a); err != nil {
		return httpadapter.WriteBadRequest(c, "ERR0002", err)
	}

	acc, err := h.uc.UpdateAccountLimits(ctx, accID, orgID, a.Limits)
	if err != nil {
		return httpadapter.WriteBadRequest(c, "ERR0003", err)
	}

	return c.JSON(http.StatusOK, AccountToPutAccountResponse(acc))
}

func (h Handler) UpdateAccountStatus(c echo.Context) error {
	ctx := c.Request().Context()

	orgID := auth.GetTenant(c, auth.DefaultTenantHeader)

	accID, err := accounts.ParseAccountID(c.Param("accountID"))
	if err != nil {
		return httpadapter.WriteBadRequest(c, "ERR0001", err)
	}

	a := new(PutAccountStatusRequest)
	if err := c.Bind(a); err != nil {
		return httpadapter.WriteBadRequest(c, "ERR0001", err)
	}

	if err := c.Validate(a); err != nil {
		return httpadapter.WriteBadRequest(c, "ERR0002", err)
	}

	acc, err := h.uc.UpdateAccountStatus(ctx, accID, orgID, accounts.Status(a.Status))
	if err != nil {
		return httpadapter.WriteBadRequest(c, "ERR0003", err)
	}

	return c.JSON(http.StatusOK, AccountToPutAccountResponse(acc))
}

func (h Handler) ProcessEntry(c echo.Context) error {
	ctx := c.Request().Context()

	e := new(PostEntryRequest)
	if code, err := bindAccountRequest(c, e); err != nil {
		return httpadapter.WriteBadRequest(c, code, err)
	}

	if err := c.Validate(e); err != nil {
		return httpadapter.WriteBadRequest(c, "ERR0002", err)
	}

	accountID, err := accounts.ParseAccountID(e.AccountID)
	if err != nil {
		return httpadapter.WriteBadRequest(c, "ERR0002", err)
	}
	e.AccountID = accountID

	acc, err := h.uc.ProcessEntry(ctx, e.ToEntity())
	if err != nil {
		return httpadapter.WriteBadRequest(c, "ERR0003", err)
	}

	return c.JSON(http.StatusOK, AccountToPostAccountResponse(acc))
}

// bindAccountRequest preserves the existing bind error mapping while treating a
// non-string JSON account_id as DTO validation (ERR0002) instead of a generic
// bind failure (ERR0001).
func bindAccountRequest(c echo.Context, dst any) (string, error) {
	body, err := io.ReadAll(c.Request().Body)
	if err != nil {
		return httpadapter.CodeInvalidRequest, err
	}
	c.Request().Body = io.NopCloser(bytes.NewReader(body))

	if err := c.Bind(dst); err != nil {
		var payload map[string]json.RawMessage
		if json.Unmarshal(body, &payload) == nil {
			if raw, ok := payload["account_id"]; ok && (len(raw) == 0 || raw[0] != '"') {
				return httpadapter.CodeValidation, accounts.ErrInvalidAccountID
			}
		}
		return httpadapter.CodeInvalidRequest, err
	}
	return "", nil
}
