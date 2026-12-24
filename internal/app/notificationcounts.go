package app

import (
	"context"
	"time"
)

type DMOutcome string

const (
	DMDelivered DMOutcome = "delivered"
	DMRefused   DMOutcome = "refused"
)

type NotificationCounts struct {
	Day       string
	Members   int
	Queued    int
	Delivered int
	Refused   int
}

type NotificationCountStore interface {
	OpenCountDays(ctx context.Context, before string) ([]string, error)
	CloseCountDay(ctx context.Context, day string, members int) (NotificationCounts, bool, error)
}

func CountDay(at time.Time) string {
	return at.UTC().Format(time.DateOnly)
}
