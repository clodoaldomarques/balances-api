package domain

import "time"

type Entry struct {
	CorrelationID  string
	ProcessingCode string
	AccountID      string
	OrgID          string
	Impacts        []Impact
	CreatedAt      time.Time
}
