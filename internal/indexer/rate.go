package indexer

import "time"

// rateMeter measures throughput between progress log lines. The zero value is
// ready to use. It is not safe for concurrent use.
type rateMeter struct {
	lastCount int64
	lastTime  time.Time
}

// sample returns the items per second since the previous sample (since start for
// the first one) and the average since start.
func (m *rateMeter) sample(count int64, start, now time.Time) (current, average float64) {
	since := m.lastTime
	if since.IsZero() {
		since = start
	}
	average = perSecond(count, now.Sub(start))
	// With no time elapsed, keep the items for the next sample.
	if now.After(since) {
		current = perSecond(count-m.lastCount, now.Sub(since))
		m.lastCount, m.lastTime = count, now
	}
	return current, average
}

func perSecond(count int64, d time.Duration) float64 {
	if d <= 0 {
		return 0
	}
	return float64(count) / d.Seconds()
}
