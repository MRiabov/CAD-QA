package shared

import "time"

// Default flush cadence from run-contract.md#42-flush-rule.
const (
	DefaultFlushInterval = 30 * time.Second
	DefaultFlushRows     = int64(10_000)
)

// FlushPolicy is one run's Parquet commit cadence: a pipeline stage flushes its
// held rows at most every Interval or every Rows rows, whichever comes first.
type FlushPolicy struct {
	Interval time.Duration
	Rows     int64
}

// Normalized applies the documented defaults to a zero-valued policy.
func (p FlushPolicy) Normalized() FlushPolicy {
	if p.Interval <= 0 {
		p.Interval = DefaultFlushInterval
	}
	if p.Rows < 1 {
		p.Rows = DefaultFlushRows
	}
	return p
}

// FlushTracker answers whether a shard should commit the rows it holds. One
// tracker belongs to one part; a shard-owned part has one writer, so the
// tracker needs no locking.
type FlushTracker struct {
	policy  FlushPolicy
	last    time.Time
	pending int64
}

// NewFlushTracker starts a tracker whose first commit is due one interval after
// creation, or as soon as Rows rows are held.
func NewFlushTracker(policy FlushPolicy) *FlushTracker {
	return &FlushTracker{policy: policy.Normalized(), last: time.Now()}
}

// Add records rows that a part now holds but has not committed.
func (t *FlushTracker) Add(rows int64) {
	t.pending += rows
}

// Due reports whether the held rows have reached a commit trigger.
func (t *FlushTracker) Due() bool {
	return t.pending >= t.policy.Rows || time.Since(t.last) >= t.policy.Interval
}

// Reset records a commit: the part holds no uncommitted rows and the interval
// restarts.
func (t *FlushTracker) Reset() {
	t.pending = 0
	t.last = time.Now()
}
