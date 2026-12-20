package app_test

import (
	"sync"
	"testing"
	"time"

	"vacant/internal/app"
	"vacant/internal/testkit"
)

func TestSearchCooldownRequiresAClock(t *testing.T) {
	cooldown, err := app.NewSearchCooldown(nil)
	if err == nil || cooldown != nil {
		t.Fatalf("NewSearchCooldown(nil) = (%v, %v), want error", cooldown, err)
	}
}

func TestSearchCooldownAllowsFirstSearchAndRejectsInsideCooldown(t *testing.T) {
	start := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	clock := testkit.NewFakeClock(start)
	cooldown, err := app.NewSearchCooldown(clock)
	if err != nil {
		t.Fatalf("NewSearchCooldown: %v", err)
	}

	if wait := cooldown.Take("user-1"); wait != 0 {
		t.Fatalf("first wait = %v, want 0", wait)
	}
	if wait := cooldown.Take("user-1"); wait != 5*time.Second {
		t.Fatalf("immediate repeat wait = %v, want 5s", wait)
	}

	clock.Advance(1500 * time.Millisecond)
	if wait := cooldown.Take("user-1"); wait != 3500*time.Millisecond {
		t.Fatalf("repeat wait at 1.5s = %v, want 3.5s", wait)
	}

	clock.Advance(3499 * time.Millisecond)
	if wait := cooldown.Take("user-1"); wait != time.Millisecond {
		t.Fatalf("repeat wait at 4.999s = %v, want 1ms", wait)
	}

	clock.Advance(time.Millisecond)
	if wait := cooldown.Take("user-1"); wait != 0 {
		t.Fatalf("wait at exact 5s boundary = %v, want 0", wait)
	}
	if wait := cooldown.Take("user-1"); wait != 5*time.Second {
		t.Fatalf("wait right after reset = %v, want 5s", wait)
	}
}

func TestSearchCooldownAllowsNextSearchAfterClockAdvancesPastCooldown(t *testing.T) {
	start := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	clock := testkit.NewFakeClock(start)
	cooldown, err := app.NewSearchCooldown(clock)
	if err != nil {
		t.Fatalf("NewSearchCooldown: %v", err)
	}

	if wait := cooldown.Take("user-1"); wait != 0 {
		t.Fatalf("first wait = %v, want 0", wait)
	}
	clock.Advance(6 * time.Second)
	if wait := cooldown.Take("user-1"); wait != 0 {
		t.Fatalf("wait after 6s = %v, want 0", wait)
	}
}

func TestSearchCooldownIsolatesDifferentUsers(t *testing.T) {
	start := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	clock := testkit.NewFakeClock(start)
	cooldown, err := app.NewSearchCooldown(clock)
	if err != nil {
		t.Fatalf("NewSearchCooldown: %v", err)
	}

	if wait := cooldown.Take("user-1"); wait != 0 {
		t.Fatalf("user-1 first wait = %v, want 0", wait)
	}
	clock.Advance(2 * time.Second)
	if wait := cooldown.Take("user-2"); wait != 0 {
		t.Fatalf("user-2 first wait = %v, want 0", wait)
	}
	if wait := cooldown.Take("user-1"); wait != 3*time.Second {
		t.Fatalf("user-1 wait = %v, want 3s", wait)
	}
	if wait := cooldown.Take("user-2"); wait != 5*time.Second {
		t.Fatalf("user-2 wait = %v, want 5s", wait)
	}

	clock.Advance(3 * time.Second)
	if wait := cooldown.Take("user-1"); wait != 0 {
		t.Fatalf("user-1 wait after 5s = %v, want 0", wait)
	}
	if wait := cooldown.Take("user-2"); wait != 2*time.Second {
		t.Fatalf("user-2 wait after 3s = %v, want 2s", wait)
	}
}

func TestSearchCooldownDropsExpiredEntriesOnEachCall(t *testing.T) {
	start := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	clock := testkit.NewFakeClock(start)
	cooldown, err := app.NewSearchCooldown(clock)
	if err != nil {
		t.Fatalf("NewSearchCooldown: %v", err)
	}

	if wait := cooldown.Take("user-1"); wait != 0 {
		t.Fatalf("user-1 wait = %v, want 0", wait)
	}
	if wait := cooldown.Take("user-2"); wait != 0 {
		t.Fatalf("user-2 wait = %v, want 0", wait)
	}
	clock.Advance(3 * time.Second)
	if wait := cooldown.Take("user-3"); wait != 0 {
		t.Fatalf("user-3 wait = %v, want 0", wait)
	}
	if got := cooldown.EntryCount(); got != 3 {
		t.Fatalf("EntryCount = %d, want 3", got)
	}

	clock.Advance(2 * time.Second)
	if wait := cooldown.Take("user-4"); wait != 0 {
		t.Fatalf("user-4 wait = %v, want 0", wait)
	}
	if got := cooldown.EntryCount(); got != 2 {
		t.Fatalf("EntryCount after user-1 and user-2 expired = %d, want 2", got)
	}

	clock.Advance(5 * time.Second)
	if wait := cooldown.Take("user-5"); wait != 0 {
		t.Fatalf("user-5 wait = %v, want 0", wait)
	}
	if got := cooldown.EntryCount(); got != 1 {
		t.Fatalf("EntryCount after user-3 and user-4 expired = %d, want 1", got)
	}
}

func TestCooldownSecondsRoundsUpToWholeSeconds(t *testing.T) {
	cases := []struct {
		wait time.Duration
		want int
	}{
		{-time.Second, 0},
		{0, 0},
		{time.Nanosecond, 1},
		{999 * time.Millisecond, 1},
		{time.Second, 1},
		{time.Second + time.Nanosecond, 2},
		{4*time.Second + time.Millisecond, 5},
		{5 * time.Second, 5},
	}

	for _, tc := range cases {
		if got := app.CooldownSeconds(tc.wait); got != tc.want {
			t.Errorf("CooldownSeconds(%v) = %d, want %d", tc.wait, got, tc.want)
		}
	}
}

func TestSearchCooldownSupportsConcurrentCalls(t *testing.T) {
	clock := testkit.NewFakeClock(time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC))
	cooldown, err := app.NewSearchCooldown(clock)
	if err != nil {
		t.Fatalf("NewSearchCooldown: %v", err)
	}

	var wg sync.WaitGroup
	allowed := make(chan time.Duration, 16)
	for range 16 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			allowed <- cooldown.Take("shared-user")
		}()
	}
	wg.Wait()
	close(allowed)

	zeroes := 0
	for wait := range allowed {
		if wait == 0 {
			zeroes++
		}
	}
	if zeroes != 1 {
		t.Fatalf("concurrent zeroes = %d, want 1", zeroes)
	}
}
