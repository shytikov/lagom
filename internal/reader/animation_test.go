package reader

import (
	"testing"
	"time"
)

func TestStreamIntervalVariesWithoutAccumulatingDelay(t *testing.T) {
	previousOffset := 0
	var total time.Duration
	for _, burst := range []struct {
		tokens int
		offset int
		want   time.Duration
	}{
		{1, 45, 72500 * time.Microsecond},
		{2, -45, 55 * time.Millisecond},
		{1, 30, 87500 * time.Microsecond},
		{3, 0, 135 * time.Millisecond},
	} {
		delay := streamInterval(burst.tokens, 20, burst.offset-previousOffset)
		if delay != burst.want {
			t.Errorf("%d-token interval = %s, want %s", burst.tokens, delay, burst.want)
		}
		total += delay
		previousOffset = burst.offset
	}
	if want := 350 * time.Millisecond; total != want {
		t.Errorf("seven tokens at 20 tok/s took %s, want %s", total, want)
	}
	for _, speed := range []int{MinSpeed, MaxSpeed} {
		if got := streamInterval(1, speed, -2*maxStreamJitter); got <= 0 {
			t.Errorf("shortest interval at %d tok/s = %s, want a positive delay", speed, got)
		}
	}
}
