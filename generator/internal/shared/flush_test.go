package shared

import (
	"testing"
	"time"
)

func TestFlushPolicyNormalizedDefaults(t *testing.T) {
	policy := FlushPolicy{}.Normalized()
	if policy.Interval != DefaultFlushInterval {
		t.Fatalf("interval = %s, want %s", policy.Interval, DefaultFlushInterval)
	}
	if policy.Rows != DefaultFlushRows {
		t.Fatalf("rows = %d, want %d", policy.Rows, DefaultFlushRows)
	}
}

// TestFlushTrackerTriggersOnRows pins the row half of
// run-contract.md#42-flush-rule: a shard commits when it holds --flush-rows
// rows, and a commit empties the held rows.
func TestFlushTrackerTriggersOnRows(t *testing.T) {
	tracker := NewFlushTracker(FlushPolicy{Interval: time.Hour, Rows: 2})
	if tracker.Due() {
		t.Fatalf("an empty tracker is due")
	}
	tracker.Add(1)
	if tracker.Due() {
		t.Fatalf("one of two rows is due")
	}
	tracker.Add(1)
	if !tracker.Due() {
		t.Fatalf("two of two rows is not due")
	}
	tracker.Reset()
	if tracker.Due() {
		t.Fatalf("a tracker is due after a commit")
	}
}

// TestFlushTrackerTriggersOnInterval pins the interval half: rows held for the
// flush interval are committed even below --flush-rows.
func TestFlushTrackerTriggersOnInterval(t *testing.T) {
	tracker := NewFlushTracker(FlushPolicy{Interval: time.Nanosecond, Rows: 1_000})
	tracker.Add(1)
	if !tracker.Due() {
		t.Fatalf("a tracker past its interval is not due")
	}
}
