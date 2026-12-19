package domain

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestDay(t *testing.T) {
	t.Run("truncates to midnight UTC", func(t *testing.T) {
		got := Day(time.Date(2024, 12, 5, 18, 30, 45, 123, time.UTC))

		assert.Equal(t, time.Date(2024, 12, 5, 0, 0, 0, 0, time.UTC), got)
	})

	t.Run("keeps the wall-clock calendar day of a non-UTC timestamp", func(t *testing.T) {
		brt := time.FixedZone("BRT", -3*60*60)
		got := Day(time.Date(2024, 12, 5, 23, 30, 0, 0, brt))

		assert.Equal(t, time.Date(2024, 12, 5, 0, 0, 0, 0, time.UTC), got)
	})
}
