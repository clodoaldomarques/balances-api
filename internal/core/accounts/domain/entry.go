package domain

import "time"

type Entry struct {
	CorrelationID  string
	ProcessingCode string
	AccountID      int64
	OrgID          string
	Impacts        []Impact
	CreatedAt      time.Time
}
