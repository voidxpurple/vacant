package app

import (
	"errors"
	"sync"
	"time"
)

const SearchCooldownDuration = 5 * time.Second

type SearchCooldown struct {
	clock Clock

	mu    sync.Mutex
	until map[string]time.Time
}

func NewSearchCooldown(clock Clock) (*SearchCooldown, error) {
	if clock == nil {
		return nil, errors.New("search cooldown needs a clock")
	}
	return &SearchCooldown{
		clock: clock,
		until: map[string]time.Time{},
	}, nil
}

func (c *SearchCooldown) Take(userID string) time.Duration {
	c.mu.Lock()
	defer c.mu.Unlock()
	now := c.clock.Now()
	for id, expires := range c.until {
		if !expires.After(now) {
			delete(c.until, id)
		}
	}
	if expires, active := c.until[userID]; active {
		return expires.Sub(now)
	}
	c.until[userID] = now.Add(SearchCooldownDuration)
	return 0
}

func CooldownSeconds(wait time.Duration) int {
	if wait <= 0 {
		return 0
	}
	return int((wait-1)/time.Second + 1)
}
