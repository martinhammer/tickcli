// SPDX-License-Identifier: GPL-3.0-or-later

package tickbuddy

import (
	"context"
	"regexp"
	"strings"
	"testing"

	"github.com/martinhammer/tickcli/tickbuddy/tickbuddytest"
)

var quotedUUID = regexp.MustCompile(`^"[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}"$`)

// keysFor are the Idempotency-Key headers of the logged requests ending in
// suffix, in order.
func keysFor(s *tickbuddytest.Server, suffix string) []string {
	var out []string
	keys := s.LoggedKeys()
	for i, r := range s.Logged() {
		if strings.HasSuffix(r, suffix) {
			out = append(out, keys[i])
		}
	}
	return out
}

// TestIdempotencyKey: every write that isn't safe to repeat sends a new key
// and, when its answer is lost, is retried with the same key, so the write
// lands once.
func TestIdempotencyKey(t *testing.T) {
	s, c, _ := setup(t)
	ctx := context.Background()
	s.Today = "2026-12-09"
	cof := s.AddTrack("Coffee", "counter")
	ex := s.AddTrack("Exercise", "boolean")
	run := s.AddNumber("Run", "km", 1, false)
	d := day.String()
	dup := &NoteEdit{Text: "x", Append: true, AllowDuplicate: true}
	week := GoalPeriod{Unit: PeriodWeek, Count: 1}
	var goalID int

	for _, tc := range []struct {
		name, suffix string
		call         func() error
		check        func() bool
	}{
		{"add", "/ticks/increment", func() error { _, err := c.Add(ctx, cof, day, 2, nil); return err }, func() bool { return s.Tick(cof, d) == 2 }},
		{"create track", "/api/tracks", func() error { _, err := c.CreateTrack(ctx, "Tea", TypeCounter, nil); return err }, func() bool { s.Mu.Lock(); defer s.Mu.Unlock(); return len(s.Tracks) == 4 }},
		{"set with a duplicate append", "/ticks/set", func() error { _, err := c.SetYesNo(ctx, ex, day, true, dup); return err }, func() bool { n, _ := s.Note(ex, d); return n == "x" }},
		{"append a duplicate", "/notes/append", func() error { _, err := c.AppendNote(ctx, ex, day, "x", true); return err }, func() bool { n, _ := s.Note(ex, d); return n == "x\nx" }},
		{"add with a duplicate append", "/ticks/increment", func() error { _, err := c.Add(ctx, cof, day, 1, dup); return err }, func() bool { n, _ := s.Note(cof, d); return s.Tick(cof, d) == 3 && n == "x" }},
		{"create goal", "/api/goals", func() error {
			g, err := c.CreateGoal(ctx, run, GoalFields{Comparison: GoalAtLeast, Value: "20", Aggregate: GoalSum, Period: week}, date(t, "2026-12-01"))
			goalID = g.ID
			return err
		}, func() bool { g, ok := s.GoalOf(run); return ok && len(g.Versions) == 1 }},
		{"add a goal version", "/versions", func() error {
			_, err := c.AddGoalVersion(ctx, goalID, GoalFields{Comparison: GoalAtLeast, Value: "25", Aggregate: GoalSum, Period: week}, Date{})
			return err
		}, func() bool { g, _ := s.GoalOf(run); return len(g.Versions) == 2 }},
	} {
		replays := s.Replays
		s.ApplyThenFail = 1
		if err := tc.call(); err != nil {
			t.Errorf("%s: %v", tc.name, err)
			continue
		}
		if !tc.check() {
			t.Errorf("%s: didn't land exactly once", tc.name)
		}
		keys := keysFor(s, tc.suffix)
		last := keys[len(keys)-2:]
		if !quotedUUID.MatchString(last[0]) || last[0] != last[1] || s.Replays != replays+1 {
			t.Errorf("%s: keys %v, replays %d", tc.name, last, s.Replays-replays)
		}
		if len(keys) > 2 && keys[len(keys)-3] == last[0] {
			t.Errorf("%s: the key of the call before reused", tc.name)
		}
	}

	// A new key for each call
	if _, err := c.Add(ctx, cof, day, 1, nil); err != nil {
		t.Fatal(err)
	}
	keys := keysFor(s, "/ticks/increment")
	if keys[len(keys)-1] == keys[len(keys)-2] || s.Tick(cof, d) != 4 {
		t.Errorf("keys %v, count %d", keys[len(keys)-2:], s.Tick(cof, d))
	}

	// 409 requestInProgress: retried with the same key
	s.InProgressNext = 1
	if _, err := c.Add(ctx, cof, day, 1, nil); err != nil || s.Tick(cof, d) != 5 {
		t.Errorf("after requestInProgress: %v, count %d", err, s.Tick(cof, d))
	}
	keys = keysFor(s, "/ticks/increment")
	if keys[len(keys)-1] != keys[len(keys)-2] {
		t.Errorf("keys %v", keys[len(keys)-2:])
	}

	// Safe calls carry no key
	if _, err := c.SetCount(ctx, cof, day, 7, AppendNote("y")); err != nil {
		t.Fatal(err)
	}
	if k := keysFor(s, "/ticks/set"); k[len(k)-1] != "" {
		t.Errorf("set with a plain append sent key %s", k[len(k)-1])
	}

	// Without idempotencyKey: no header, no retry
	s2, c2, _ := setup(t)
	s2.Features["idempotencyKey"] = false
	cof2 := s2.AddTrack("Coffee", "counter")
	s2.ApplyThenFail = 1
	if _, err := c2.Add(ctx, cof2, day, 1, nil); err == nil {
		t.Error("add retried without idempotencyKey")
	}
	if k := keysFor(s2, "/ticks/increment"); len(k) != 1 || k[0] != "" {
		t.Errorf("keys without the flag: %q", k)
	}
}

func TestNewUUID(t *testing.T) {
	seen := map[string]bool{}
	for range 100 {
		u, err := newUUID()
		if err != nil || !quotedUUID.MatchString(`"`+u+`"`) || seen[u] {
			t.Fatalf("%s %v", u, err)
		}
		seen[u] = true
	}
}
