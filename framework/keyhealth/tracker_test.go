package keyhealth

import (
	"testing"
	"time"

	"github.com/maximhq/bifrost/core/schemas"
)

func newTestTracker() *Tracker {
	t := NewTracker(nil, nil)
	base := time.Now()
	t.now = func() time.Time { return base }
	return t
}

func TestRecordFailureCooldowns(t *testing.T) {
	tr := newTestTracker()

	cases := []struct {
		class      schemas.FailureClass
		wantState  string
		min, max   time.Duration
	}{
		{schemas.FailureClassCredential, StateCooling, 29 * time.Minute, 31 * time.Minute},
		{schemas.FailureClassQuota, StateCooling, 29 * time.Minute, 31 * time.Minute},
		{schemas.FailureClassRateLimit, StateCooling, 59 * time.Second, 61 * time.Second},
		{schemas.FailureClassModelAccess, StateCooling, 4 * time.Minute, 6 * time.Minute},
		{schemas.FailureClassModelGone, StateCooling, 9 * time.Minute, 11 * time.Minute},
		{schemas.FailureClassRegionBlocked, StateCooling, 9 * time.Minute, 11 * time.Minute},
		{schemas.FailureClassTransient, StateDegraded, 0, 0},
		{schemas.FailureClassUnknown, StateDegraded, 0, 0},
	}
	for i, tc := range cases {
		id := "k" + string(rune('a'+i))
		tr.RecordFailure(id, "openai", tc.class, "boom")
		row, ok := tr.SnapshotForKey(id)
		if !ok {
			t.Fatalf("%s: no snapshot", tc.class)
		}
		if row.State != tc.wantState {
			t.Errorf("%s: state = %q, want %q", tc.class, row.State, tc.wantState)
		}
		if tc.min == 0 && tc.max == 0 {
			if row.CooldownUntil != nil {
				t.Errorf("%s: unexpected cooldown", tc.class)
			}
			continue
		}
		if row.CooldownUntil == nil {
			t.Fatalf("%s: expected cooldown", tc.class)
		}
		d := row.CooldownUntil.Sub(time.Now())
		if d < tc.min || d > tc.max {
			t.Errorf("%s: cooldown = %v, want in [%v,%v]", tc.class, d, tc.min, tc.max)
		}
	}
}

func TestRateLimitBackoff(t *testing.T) {
	tr := newTestTracker()
	tr.RecordFailure("k", "openai", schemas.FailureClassRateLimit, "429")
	row, _ := tr.SnapshotForKey("k")
	first := row.CooldownUntil.Sub(time.Now())
	tr.RecordFailure("k", "openai", schemas.FailureClassRateLimit, "429")
	row, _ = tr.SnapshotForKey("k")
	second := row.CooldownUntil.Sub(time.Now())
	if second < 2*first {
		t.Errorf("backoff: second=%v not >= 2x first=%v", second, first)
	}
}

func TestRecordSuccessResets(t *testing.T) {
	tr := newTestTracker()
	tr.RecordFailure("k", "openai", schemas.FailureClassCredential, "401")
	if !tr.IsCoolingDown("k") {
		t.Fatal("expected cooling down after credential failure")
	}
	tr.RecordSuccess("k")
	if tr.IsCoolingDown("k") {
		t.Fatal("still cooling after success")
	}
	row, _ := tr.SnapshotForKey("k")
	if row.State != StateHealthy || row.ConsecutiveFailures != 0 || row.LastError != "" {
		t.Errorf("unexpected row after success: %+v", row)
	}
}

func TestFilterSoftBehavior(t *testing.T) {
	tr := newTestTracker()
	tr.RecordFailure("cooling", "openai", schemas.FailureClassCredential, "401")
	keys := []schemas.Key{{ID: "cooling"}, {ID: "fresh"}}
	got, err := tr.Filter(nil, "openai", "gpt-x", keys)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].ID != "fresh" {
		t.Errorf("filter kept %d keys, want [fresh]", len(got))
	}

	all := []schemas.Key{{ID: "cooling"}}
	got, err = tr.Filter(nil, "openai", "gpt-x", all)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].ID != "cooling" {
		t.Errorf("soft filter must return original set, got %v", got)
	}
}

func TestCooldownExpiry(t *testing.T) {
	tr := newTestTracker()
	tr.RecordFailure("k", "openai", schemas.FailureClassRateLimit, "429")
	if !tr.IsCoolingDown("k") {
		t.Fatal("expected cooling")
	}
	base := tr.now
	tr.now = func() time.Time { return base().Add(2 * time.Minute) }
	if tr.IsCoolingDown("k") {
		t.Fatal("cooldown should have expired")
	}
	keys := []schemas.Key{{ID: "k"}}
	got, _ := tr.Filter(nil, "openai", "m", keys)
	if len(got) != 1 {
		t.Errorf("expired key should pass filter, got %d", len(got))
	}
}
