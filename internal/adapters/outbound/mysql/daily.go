package mysql

import (
	"context"
	"database/sql"
	"errors"
	"time"

	daily "github.com/clodoaldomarques/balances-api/internal/core/daily/domain"
	dailyports "github.com/clodoaldomarques/balances-api/internal/core/daily/ports"
	"github.com/clodoaldomarques/core-sdk/pkg/commons"
	"github.com/clodoaldomarques/core-sdk/pkg/zap/logger"
)

var (
	SELECT_LAST_BALANCE_BEFORE = `select db.date, db.account_id, db.org_id, db.balances, db.version from daily_balances db where db.account_id = ? and db.org_id = ? and db.date < ? order by db.date DESC limit 1`
	SELECT_BALANCES_BY_PERIOD  = `select db.date, db.account_id, db.org_id, db.balances, db.version from daily_balances db where db.account_id = ? and db.org_id = ? and db.date BETWEEN ? and ? order by db.date`
)

var _ dailyports.DailyBalanceRepository = (*Repository)(nil)

// DailyBalance is the MySQL representation of a daily_balances row.
type DailyBalance struct {
	Date      time.Time          `json:"date"`
	AccountID string             `json:"account_id"`
	OrgID     string             `json:"org_id"`
	Balances  commons.DecimalMap `json:"balances"`
	Version   int64              `json:"version"`
}

func (b DailyBalance) toDailyEntity() daily.Balance {
	return daily.Balance{
		Date:      b.Date,
		AccountID: b.AccountID,
		OrgID:     b.OrgID,
		Balances:  b.Balances,
		Version:   b.Version,
	}
}

func (r Repository) RetrieveLastBalanceBefore(ctx context.Context, accountID string, orgID string, date time.Time) (daily.Balance, bool, error) {
	var b DailyBalance
	err := r.db.QueryRowContext(ctx, SELECT_LAST_BALANCE_BEFORE, accountID, orgID, date).Scan(
		&b.Date,
		&b.AccountID,
		&b.OrgID,
		&b.Balances,
		&b.Version,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return daily.Balance{}, false, nil
	}
	if err != nil {
		logger.Error(ctx, "error on retrieve last balance before date", logger.Fields{
			"account": accountID,
			"org":     orgID,
			"date":    date,
			"error":   err.Error(),
			"sql":     SELECT_LAST_BALANCE_BEFORE,
		})
		return daily.Balance{}, false, err
	}

	return b.toDailyEntity(), true, nil
}

func (r Repository) RetrieveBalanceByPeriod(ctx context.Context, accountID string, orgID string, initialDate, finalDate time.Time) ([]daily.Balance, error) {
	rows, err := r.db.QueryContext(ctx, SELECT_BALANCES_BY_PERIOD, accountID, orgID, initialDate, finalDate)
	if err != nil {
		logger.Error(ctx, "error on retrieve balances by period", logger.Fields{
			"account":      accountID,
			"org":          orgID,
			"initial_date": initialDate,
			"final_date":   finalDate,
			"error":        err.Error(),
			"sql":          SELECT_BALANCES_BY_PERIOD,
		})
		return nil, err
	}
	defer rows.Close()

	balances := make([]daily.Balance, 0)
	for rows.Next() {
		var b DailyBalance
		if err := rows.Scan(
			&b.Date,
			&b.AccountID,
			&b.OrgID,
			&b.Balances,
			&b.Version,
		); err != nil {
			logger.Error(ctx, "error on scan balance by period", logger.Fields{
				"account":      accountID,
				"org":          orgID,
				"initial_date": initialDate,
				"final_date":   finalDate,
				"error":        err.Error(),
				"sql":          SELECT_BALANCES_BY_PERIOD,
			})
			return nil, err
		}
		balances = append(balances, b.toDailyEntity())
	}

	if err := rows.Err(); err != nil {
		logger.Error(ctx, "error on iterate balances by period", logger.Fields{
			"account":      accountID,
			"org":          orgID,
			"initial_date": initialDate,
			"final_date":   finalDate,
			"error":        err.Error(),
			"sql":          SELECT_BALANCES_BY_PERIOD,
		})
		return nil, err
	}

	return balances, nil
}
