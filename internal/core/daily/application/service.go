package application

import (
	"context"
	"sort"
	"time"

	"github.com/clodoaldomarques/balances-api/internal/core/daily/domain"
	"github.com/clodoaldomarques/balances-api/internal/core/daily/ports"
)

var _ ports.RetrieveBalanceByPeriodUseCase = (*Service)(nil)

// Service implements the daily balance query use case over the read model
// projected by balances-worker.
type Service struct {
	r ports.DailyBalanceRepository
}

func NewService(r ports.DailyBalanceRepository) *Service {
	return &Service{r: r}
}

// RetrieveBalanceByPeriod returns the daily balances of an account and
// organization in an inclusive calendar-day period. The period is normalized
// to the day granularity used by daily_balances, so callers may pass any time
// within the first and last days.
//
// The read model only stores rows for days that had a movement or that were
// materialized by the write path. To make the series continuous, the returned
// slice repeats the most recent balance on every day without a stored row.
//
// When the account already has a balance before initialDate, that balance is
// the seed: the series starts at initialDate, so a query whose period has no
// stored rows still returns the carried balance instead of an empty list. When
// there is no earlier balance, the series starts at the first stored row and
// days before it are not synthesized, because there is nothing to carry
// forward.
func (s Service) RetrieveBalanceByPeriod(ctx context.Context, accountID string, orgID string, initialDate, finalDate time.Time) ([]domain.Balance, error) {
	initialDate = domain.Day(initialDate)
	finalDate = domain.Day(finalDate)

	if initialDate.After(finalDate) {
		return nil, domain.ErrInvalidPeriod
	}

	balances, err := s.r.RetrieveBalanceByPeriod(ctx, accountID, orgID, initialDate, finalDate)
	if err != nil {
		return nil, err
	}

	seed, found, err := s.r.RetrieveLastBalanceBefore(ctx, accountID, orgID, initialDate)
	if err != nil {
		return nil, err
	}

	if !found {
		return fillDailyGaps(nil, initialDate, balances, finalDate), nil
	}

	return fillDailyGaps(&seed, initialDate, balances, finalDate), nil
}

// fillDailyGaps extends the stored series to every calendar day of the period,
// repeating the most recent balance when a day has no row. When seed is not
// nil it fills from initialDate up to the first stored row (or finalDate when
// there is none). The repository already returns rows ordered by date, but the
// slice is sorted defensively before the walk.
func fillDailyGaps(seed *domain.Balance, initialDate time.Time, balances []domain.Balance, finalDate time.Time) []domain.Balance {
	rows := make([]domain.Balance, len(balances))
	copy(rows, balances)
	sort.SliceStable(rows, func(i, j int) bool {
		return rows[i].Date.Before(rows[j].Date)
	})

	if seed == nil && len(rows) == 0 {
		return balances
	}

	capacity := len(rows)
	if seed != nil {
		capacity += int(finalDate.Sub(initialDate).Hours()/24) + 1
	}

	filled := make([]domain.Balance, 0, capacity)

	if seed != nil {
		next := finalDate.AddDate(0, 0, 1)
		if len(rows) > 0 {
			next = rows[0].Date
		}
		for day := initialDate; day.Before(next); day = day.AddDate(0, 0, 1) {
			gap := *seed
			gap.Date = day
			filled = append(filled, gap)
		}
	}

	for i, row := range rows {
		filled = append(filled, row)

		next := finalDate.AddDate(0, 0, 1)
		if i+1 < len(rows) {
			next = rows[i+1].Date
		}

		for day := row.Date.AddDate(0, 0, 1); day.Before(next); day = day.AddDate(0, 0, 1) {
			gap := row
			gap.Date = day
			filled = append(filled, gap)
		}
	}

	return filled
}
