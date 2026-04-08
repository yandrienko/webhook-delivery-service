package backoff

import (
	"math/rand"
	"testing"
	"time"
)

func TestExponentialJitterGrowthAndCap(t *testing.T) {
	t.Parallel()

	rng := rand.New(rand.NewSource(1))
	base := 500 * time.Millisecond
	max := 5 * time.Second

	got1 := ExponentialJitter(1, base, max, 0, rng)
	got2 := ExponentialJitter(2, base, max, 0, rng)
	got5 := ExponentialJitter(5, base, max, 0, rng)
	got10 := ExponentialJitter(10, base, max, 0, rng)

	if got1 != 500*time.Millisecond {
		t.Fatalf("attempt 1: expected 500ms, got %s", got1)
	}
	if got2 != time.Second {
		t.Fatalf("attempt 2: expected 1s, got %s", got2)
	}
	if got5 != 5*time.Second {
		t.Fatalf("attempt 5: expected cap at 5s, got %s", got5)
	}
	if got10 != 5*time.Second {
		t.Fatalf("attempt 10: expected cap at 5s, got %s", got10)
	}
}

func TestExponentialJitterStaysWithinRange(t *testing.T) {
	t.Parallel()

	rng := rand.New(rand.NewSource(7))
	got := ExponentialJitter(3, time.Second, 10*time.Second, 0.25, rng)

	min := 3 * time.Second
	max := 5 * time.Second
	if got < min || got > max {
		t.Fatalf("expected delay between %s and %s, got %s", min, max, got)
	}
}
