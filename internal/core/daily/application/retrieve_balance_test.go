package application

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/clodoaldomarques/balances-api/internal/core/daily/domain"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type fakeRepository struct {
	periodRows  []domain.Balance
	periodErr   error
	seed        domain.Balance
	seedFound   bool
	seedErr     error
	periodCalls int
	seedCalls   int

	gotAccountID string
	gotOrgID     string
	gotInitial   time.Time
	gotFinal     time.Time
	gotSeedDate  time.Time
}

func (r *fakeRepository) RetrieveBalanceByPeriod(ctx context.Context, accountID string, orgID string, initialDate, finalDate time.Time) ([]domain.Balance, error) {
	r.periodCalls++
	r.gotAccountID = accountID
	r.gotOrgID = orgID
	r.gotInitial = initialDate
	r.gotFinal = finalDate
	return r.periodRows, r.periodErr
}

func (r *fakeRepository) RetrieveLastBalanceBefore(ctx context.Context, accountID string, orgID string, date time.Time) (domain.Balance, bool, error) {
	r.seedCalls++
	r.gotAccountID = accountID
	r.gotOrgID = orgID
	r.gotSeedDate = date
	return r.seed, r.seedFound, r.seedErr
}

func TestService_RetrieveBalanceByPeriod(t *testing.T) {
	t.Run("normalizes the period before querying the repository", func(t *testing.T) {
		repo := &fakeRepository{
			periodRows: []domain.Balance{{
				Date:      time.Date(2024, 12, 5, 0, 0, 0, 0, time.UTC),
				AccountID: "00000000-0000-4000-8000-000000000001",
				OrgID:     "TN-Test",
			}},
		}
		wantInitial := time.Date(2024, 12, 1, 0, 0, 0, 0, time.UTC)
		wantFinal := time.Date(2024, 12, 5, 0, 0, 0, 0, time.UTC)

		got, err := NewService(repo).RetrieveBalanceByPeriod(
			context.Background(),
			"00000000-0000-4000-8000-000000000001",
			"TN-Test",
			time.Date(2024, 12, 1, 18, 30, 0, 0, time.UTC),
			time.Date(2024, 12, 5, 6, 0, 0, 0, time.UTC),
		)

		require.NoError(t, err)
		assert.Equal(t, repo.periodRows, got)
		assert.Equal(t, wantInitial, repo.gotInitial)
		assert.Equal(t, wantFinal, repo.gotFinal)
		assert.Equal(t, "00000000-0000-4000-8000-000000000001", repo.gotAccountID)
		assert.Equal(t, "TN-Test", repo.gotOrgID)
		assert.Equal(t, wantInitial, repo.gotSeedDate)
	})

	t.Run("rejects an inverted period before querying the repository", func(t *testing.T) {
		repo := &fakeRepository{}

		got, err := NewService(repo).RetrieveBalanceByPeriod(
			context.Background(),
			"00000000-0000-4000-8000-000000000001",
			"TN-Test",
			time.Date(2024, 12, 6, 10, 0, 0, 0, time.UTC),
			time.Date(2024, 12, 5, 23, 0, 0, 0, time.UTC),
		)

		assert.Nil(t, got)
		assert.ErrorIs(t, err, domain.ErrInvalidPeriod)
		assert.Zero(t, repo.periodCalls)
		assert.Zero(t, repo.seedCalls)
	})

	t.Run("fills missing days by repeating the last stored balance", func(t *testing.T) {
		from := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
		to := time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC)
		first := domain.Balance{
			Date:      time.Date(2026, 12, 5, 0, 0, 0, 0, time.UTC),
			AccountID: "00000000-0000-4000-8000-000000000001",
			OrgID:     "TN-Test",
			Balances:  map[string]decimal.Decimal{domain.AvailableBalance: decimal.NewFromInt(100)},
			Version:   1,
		}
		second := domain.Balance{
			Date:      time.Date(2026, 12, 9, 0, 0, 0, 0, time.UTC),
			AccountID: "00000000-0000-4000-8000-000000000001",
			OrgID:     "TN-Test",
			Balances:  map[string]decimal.Decimal{domain.AvailableBalance: decimal.NewFromInt(200)},
			Version:   2,
		}
		repo := &fakeRepository{periodRows: []domain.Balance{second, first}}

		got, err := NewService(repo).RetrieveBalanceByPeriod(context.Background(), "00000000-0000-4000-8000-000000000001", "TN-Test", from, to)

		require.NoError(t, err)
		require.Len(t, got, 6)
		wantDates := []string{"2026-12-05", "2026-12-06", "2026-12-07", "2026-12-08", "2026-12-09", "2026-12-10"}
		wantVersions := []int64{1, 1, 1, 1, 2, 2}
		wantAvailable := []int64{100, 100, 100, 100, 200, 200}
		for i := range wantDates {
			assert.Equal(t, wantDates[i], got[i].Date.Format("2006-01-02"), "date at index %d", i)
			assert.Equal(t, wantVersions[i], got[i].Version, "version at index %d", i)
			assert.Equal(t, decimal.NewFromInt(wantAvailable[i]), got[i].Balances[domain.AvailableBalance], "balance at index %d", i)
		}
	})

	t.Run("does not synthesize days before the first stored balance", func(t *testing.T) {
		from := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
		to := time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC)
		first := domain.Balance{
			Date:      time.Date(2026, 12, 5, 0, 0, 0, 0, time.UTC),
			AccountID: "00000000-0000-4000-8000-000000000001",
			OrgID:     "TN-Test",
			Balances:  map[string]decimal.Decimal{domain.AvailableBalance: decimal.NewFromInt(100)},
			Version:   1,
		}
		repo := &fakeRepository{periodRows: []domain.Balance{first}}

		got, err := NewService(repo).RetrieveBalanceByPeriod(context.Background(), "00000000-0000-4000-8000-000000000001", "TN-Test", from, to)

		require.NoError(t, err)
		require.Len(t, got, 6)
		assert.Equal(t, "2026-12-05", got[0].Date.Format("2006-01-02"))
		assert.Equal(t, "2026-12-10", got[len(got)-1].Date.Format("2006-01-02"))
	})

	t.Run("uses the last balance before the period as the seed", func(t *testing.T) {
		from := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
		to := time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC)
		seed := domain.Balance{
			Date:      time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC),
			AccountID: "00000000-0000-4000-8000-000000000001",
			OrgID:     "TN-Test",
			Balances:  map[string]decimal.Decimal{domain.AvailableBalance: decimal.NewFromInt(50)},
			Version:   7,
		}
		first := domain.Balance{
			Date:      time.Date(2026, 12, 5, 0, 0, 0, 0, time.UTC),
			AccountID: "00000000-0000-4000-8000-000000000001",
			OrgID:     "TN-Test",
			Balances:  map[string]decimal.Decimal{domain.AvailableBalance: decimal.NewFromInt(100)},
			Version:   8,
		}
		second := domain.Balance{
			Date:      time.Date(2026, 12, 9, 0, 0, 0, 0, time.UTC),
			AccountID: "00000000-0000-4000-8000-000000000001",
			OrgID:     "TN-Test",
			Balances:  map[string]decimal.Decimal{domain.AvailableBalance: decimal.NewFromInt(200)},
			Version:   9,
		}
		repo := &fakeRepository{periodRows: []domain.Balance{second, first}, seed: seed, seedFound: true}

		got, err := NewService(repo).RetrieveBalanceByPeriod(context.Background(), "00000000-0000-4000-8000-000000000001", "TN-Test", from, to)

		require.NoError(t, err)
		require.Len(t, got, 10)
		wantVersions := []int64{7, 7, 7, 7, 8, 8, 8, 8, 9, 9}
		wantAvailable := []int64{50, 50, 50, 50, 100, 100, 100, 100, 200, 200}
		for i := 0; i < 10; i++ {
			assert.Equal(t, time.Date(2026, 12, i+1, 0, 0, 0, 0, time.UTC), got[i].Date, "date at index %d", i)
			assert.Equal(t, wantVersions[i], got[i].Version, "version at index %d", i)
			assert.Equal(t, decimal.NewFromInt(wantAvailable[i]), got[i].Balances[domain.AvailableBalance], "balance at index %d", i)
		}
	})

	t.Run("fills the whole period with the seed when there is no stored row", func(t *testing.T) {
		from := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
		to := time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC)
		seed := domain.Balance{
			Date:      time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC),
			AccountID: "00000000-0000-4000-8000-000000000001",
			OrgID:     "TN-Test",
			Balances:  map[string]decimal.Decimal{domain.AvailableBalance: decimal.NewFromInt(50)},
			Version:   7,
		}
		repo := &fakeRepository{seed: seed, seedFound: true}

		got, err := NewService(repo).RetrieveBalanceByPeriod(context.Background(), "00000000-0000-4000-8000-000000000001", "TN-Test", from, to)

		require.NoError(t, err)
		require.Len(t, got, 10)
		assert.Equal(t, "2026-12-01", got[0].Date.Format("2006-01-02"))
		assert.Equal(t, "2026-12-10", got[len(got)-1].Date.Format("2006-01-02"))
		for i, row := range got {
			assert.Equal(t, int64(7), row.Version, "version at index %d", i)
			assert.Equal(t, decimal.NewFromInt(50), row.Balances[domain.AvailableBalance], "balance at index %d", i)
		}
	})

	t.Run("leaves an empty series empty when there is no previous balance", func(t *testing.T) {
		repo := &fakeRepository{}

		got, err := NewService(repo).RetrieveBalanceByPeriod(
			context.Background(),
			"00000000-0000-4000-8000-000000000001",
			"TN-Test",
			time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC),
			time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC),
		)

		require.NoError(t, err)
		assert.Empty(t, got)
	})

	t.Run("propagates seed lookup errors", func(t *testing.T) {
		repo := &fakeRepository{seedErr: errors.New("seed query failed")}

		got, err := NewService(repo).RetrieveBalanceByPeriod(
			context.Background(),
			"00000000-0000-4000-8000-000000000001",
			"TN-Test",
			time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC),
			time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC),
		)

		assert.Nil(t, got)
		assert.EqualError(t, err, "seed query failed")
	})

	t.Run("propagates repository errors", func(t *testing.T) {
		repo := &fakeRepository{periodErr: errors.New("query failed")}

		got, err := NewService(repo).RetrieveBalanceByPeriod(
			context.Background(),
			"00000000-0000-4000-8000-000000000001",
			"TN-Test",
			time.Date(2024, 12, 1, 0, 0, 0, 0, time.UTC),
			time.Date(2024, 12, 5, 0, 0, 0, 0, time.UTC),
		)

		assert.Nil(t, got)
		assert.EqualError(t, err, "query failed")
		assert.Zero(t, repo.seedCalls)
	})
}
