package ports

import (
	"context"
	"time"

	"github.com/clodoaldomarques/balances-api/internal/core/daily/domain"
)

// DailyBalanceRepository is the driven port for reading the daily_balances
// read model. Writes belong to balances-worker.
type DailyBalanceRepository interface {
	// RetrieveLastBalanceBefore returns the most recent balance strictly before
	// date. The boolean is false when the account has no earlier balance.
	RetrieveLastBalanceBefore(ctx context.Context, accountID string, orgID string, date time.Time) (domain.Balance, bool, error)
	RetrieveBalanceByPeriod(ctx context.Context, accountID string, orgID string, initialDate, finalDate time.Time) ([]domain.Balance, error)
}
