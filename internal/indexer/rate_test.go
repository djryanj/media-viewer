package indexer

import (
	"testing"
	"time"
)

func TestRateMeterSlowThenFast(t *testing.T) {
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	var meter rateMeter

	steps := []struct {
		count            int64
		elapsed          time.Duration
		current, average float64
	}{
		{500, 50 * time.Second, 10, 10},
		{1000, 55 * time.Second, 100, 1000.0 / 55},
		{1500, 55 * time.Second, 0, 1500.0 / 55}, // no time has passed
		{2000, 60 * time.Second, 200, 2000.0 / 60},
	}
	for _, step := range steps {
		current, average := meter.sample(step.count, start, start.Add(step.elapsed))
		if current != step.current || average != step.average {
			t.Errorf("sample(%d at %v) = %v, %v; want %v, %v",
				step.count, step.elapsed, current, average, step.current, step.average)
		}
	}
}
