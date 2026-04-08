package backoff

import (
	"math"
	"math/rand"
	"time"
)

// ExponentialJitter returns an exponential backoff duration with symmetric jitter.
func ExponentialJitter(attempt int, base, max time.Duration, jitterFraction float64, rng *rand.Rand) time.Duration {
	if attempt < 1 {
		attempt = 1
	}

	delay := float64(base)
	delay *= math.Pow(2, float64(attempt-1))
	if delay > float64(max) {
		delay = float64(max)
	}

	if jitterFraction > 0 && rng != nil {
		spread := delay * jitterFraction
		delay = delay - spread + (rng.Float64() * 2 * spread)
	}

	if delay < float64(time.Millisecond) {
		delay = float64(time.Millisecond)
	}

	return time.Duration(delay)
}
