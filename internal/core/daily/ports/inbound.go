package ports

import (
	"context"
	"time"

	"github.com/clodoaldomarques/balances-api/internal/core/daily/domain"
)

// RetrieveBalanceByPeriodUseCase is the driving port for daily balance queries.
type RetrieveBalanceByPeriodUseCase interface {
	RetrieveBalanceByPeriod(ctx context.Context, accountID string, orgID string, initialDate, finalDate time.Time) ([]domain.Balance, error)
}
