// SPDX-License-Identifier: GPL-3.0-or-later

package tickbuddy

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/martinhammer/tickcli/tickbuddy/tickbuddytest"
)

func week() map[string]any { return map[string]any{"type": "calendar", "unit": "week", "count": 1} }

func goalVersion(fields map[string]any) map[string]any {
	v := map[string]any{"comparison": "atLeast", "value": 3, "value2": nil, "aggregate": nil, "period": week(), "options": nil, "since": "2026-11-30"}
	for k, x := range fields {
		v[k] = x
	}
	return v
}

func TestGoalDecoding(t *testing.T) {
	s, c, _ := setup(t)
	ctx := context.Background()
	s.Today = "2026-12-09"
	ex := s.AddTrack("Exercise", "boolean")
	cof := s.AddTrack("Coffee", "counter")
	run := s.AddNumber("Run", "km", 1, false)
	weight := s.AddNumber("Weight", "kg", 1, false)
	mood := s.AddChoice("Mood", true, "Bad", "OK", "Good")
	odd := s.AddTrack("Odd", "counter")
	str := s.AddTrack("Str", "counter")
	future := s.AddTrack("Future", "boolean")
	none := s.AddTrack("None", "boolean")
	s.AddGoal(ex, goalVersion(nil))
	s.AddGoal(cof, goalVersion(map[string]any{"comparison": "atMost", "value": 15}))
	s.AddGoal(run, goalVersion(map[string]any{"value": json.Number("20.5"), "aggregate": "sum"}))
	s.AddGoal(weight, goalVersion(map[string]any{"comparison": "between", "value": json.Number("70.5"), "value2": 72, "aggregate": "average"}))
	s.AddGoal(mood, goalVersion(map[string]any{"value": 2, "options": []int{2, 3}}))
	s.AddGoal(odd, goalVersion(map[string]any{"comparison": "nearly", "period": map[string]any{"type": "rolling", "window": "P7D"}, "extra": true}))
	s.AddGoal(str, goalVersion(map[string]any{"period": "P1W"}))
	s.AddGoal(future,
		goalVersion(map[string]any{"since": "2026-10-05", "until": "2026-12-01"}),
		goalVersion(map[string]any{"since": "2026-12-20", "value": 5}))
	s.Stats[ex] = map[string]any{"goals": []any{
		map[string]any{"goalId": 99, "versionId": 1, "state": "met"},
		map[string]any{"goalId": 1, "versionId": 101, "period": map[string]any{"from": "2026-12-07", "to": "2026-12-13"}, "progress": json.Number("6643777781919"), "state": "someNewState", "remaining": nil, "daysLeft": 5, "neededAtDayStart": true, "current": map[string]any{"isStreak": true, "length": 3, "from": "2026-11-16", "to": "2026-12-06"}, "periodsMet": 9, "periodsEvaluated": 11, "versions": []any{map[string]any{"id": 101, "periodsMet": 9, "periodsEvaluated": 11}}, "newField": "x"},
	}}
	s.Stats[run] = map[string]any{"goals": []any{map[string]any{"goalId": 3, "versionId": 103, "progress": json.Number("71.4"), "state": "onTrack", "remaining": json.Number("8.6")}}}
	s.Stats[odd] = map[string]any{"goals": "not a list"}

	tracks, err := c.Tracks(ctx, false)
	if err != nil {
		t.Fatal(err)
	}
	byName := map[string]Track{}
	for _, tr := range tracks {
		byName[tr.Name] = tr
	}
	for _, name := range []string{"Exercise", "Coffee", "Run", "Weight", "Mood"} {
		tr := byName[name]
		if tr.Goal == nil || !tr.GoalReadable(*tr.Goal) {
			t.Errorf("%s: goal %+v not readable", name, tr.Goal)
		}
	}
	if g := byName["Run"].Goal; g.Value.Milli() != 20500 || *g.Aggregate != GoalSum {
		t.Errorf("Run goal = %+v", g)
	}
	if g := byName["Weight"].Goal; g.Value.Milli() != 70500 || g.Value2.Milli() != 72000 {
		t.Errorf("Weight goal = %+v", g)
	}
	if g := byName["Mood"].Goal; len(g.Options) != 2 || g.Options[1] != 3 {
		t.Errorf("Mood goal = %+v", g)
	}
	for _, name := range []string{"Odd", "Str"} {
		tr := byName[name]
		if tr.Goal == nil || tr.GoalReadable(*tr.Goal) {
			t.Errorf("%s: goal %+v readable", name, tr.Goal)
		}
	}
	if byName["Future"].Goal != nil || byName["None"].Goal != nil {
		t.Errorf("Future %+v, None %+v", byName["Future"].Goal, byName["None"].Goal)
	}
	// --json passes an unreadable goal through unchanged, a missing one not at all
	b, _ := json.Marshal(byName["Odd"])
	if !strings.Contains(string(b), `"period":{"type":"rolling","window":"P7D"}`) || !strings.Contains(string(b), `"extra":true`) {
		t.Errorf("Odd as JSON: %s", b)
	}
	if b, _ := json.Marshal(byName["None"]); strings.Contains(string(b), "goal") {
		t.Errorf("None as JSON: %s", b)
	}

	stats, err := c.Stats(ctx, date(t, "2026-12-09"), 0, false, false)
	if err != nil {
		t.Fatal(err)
	}
	byID := map[int]Stats{}
	for _, st := range stats {
		byID[st.TrackID] = st
	}
	if len(byID) != 9 {
		t.Fatalf("%d stats entries", len(byID))
	}
	g, ok := byID[ex].GoalStats(1, 101)
	if !ok {
		t.Fatalf("no goal entry for goal 1: %+v", byID[ex].Goals)
	}
	if g.Progress.Milli() != 6643777781919000 || !g.NeededAtDayStart || g.Current.Length != 3 || g.Period.To != date(t, "2026-12-13") || *g.State != "someNewState" || g.VersionCounts(101).PeriodsMet != 9 {
		t.Errorf("goal entry = %+v", g)
	}
	if b, _ := json.Marshal(byID[ex]); !strings.Contains(string(b), `"newField":"x"`) || !strings.Contains(string(b), `6643777781919`) {
		t.Errorf("stats as JSON: %s", b)
	}
	if g, _ := byID[run].GoalStats(3, 103); g.Progress.Milli() != 71400 || g.Remaining.Milli() != 8600 {
		t.Errorf("Run goal entry = %+v", g)
	}
	if byID[odd].Goals != nil || byID[none].Goals != nil {
		t.Errorf("Odd %+v, None %+v", byID[odd].Goals, byID[none].Goals)
	}

	goals, err := c.Goals(ctx, future)
	if err != nil || len(goals) != 1 || len(goals[0].Versions) != 2 {
		t.Fatalf("goals = %+v %v", goals, err)
	}
	if _, ok := goals[0].Current(date(t, "2026-12-09")); ok {
		t.Error("a version from 20 Dec is current on 9 Dec")
	}
	if v, ok := goals[0].Current(date(t, "2026-12-20")); !ok || v.Value.Milli() != 5000 {
		t.Errorf("current on 20 Dec = %+v %v", v, ok)
	}
	if all, err := c.Goals(ctx, 0); err != nil || len(all) != 8 {
		t.Errorf("every goal: %d %v", len(all), err)
	}
	if _, err := c.Goals(ctx, 99); !errors.Is(err, ErrTrackNotFound) {
		t.Errorf("Goals(99) = %v", err)
	}
}

// TestDecimalBeyond32Bits: goal amounts are 64-bit on every platform.
func TestDecimalBeyond32Bits(t *testing.T) {
	var d Decimal
	if err := json.Unmarshal([]byte("6643777781919"), &d); err != nil || d.Milli() != 6643777781919000 || d.String() != "6643777781919" || d.Format(0) != "6643777781919" {
		t.Errorf("%d %s %v", d.Milli(), d, err)
	}
}

func TestGoalReadable(t *testing.T) {
	yesNo, number, choice := Track{Type: TypeYesNo}, Track{Type: TypeNumber}, Track{Type: TypeChoice}
	base := GoalVersion{Comparison: GoalAtLeast}
	two := Decimal{2000}
	sum, average := GoalSum, GoalAverage
	for _, tc := range []struct {
		name string
		t    Track
		v    GoalVersion
		want bool
	}{
		{"calendar week", yesNo, with(base, GoalPeriod{PeriodCalendar, PeriodWeek, 1}), true},
		{"calendar 2 months", yesNo, with(base, GoalPeriod{PeriodCalendar, PeriodMonth, 2}), true},
		{"calendar 1 day", yesNo, with(base, GoalPeriod{PeriodCalendar, PeriodDay, 1}), true},
		{"fixed 1 day", yesNo, with(base, GoalPeriod{PeriodFixed, PeriodDay, 1}), true},
		{"fixed 3 days", yesNo, with(base, GoalPeriod{PeriodFixed, PeriodDay, 3}), true},
		{"fixed 99 days", yesNo, with(base, GoalPeriod{PeriodFixed, PeriodDay, 99}), true},
		{"fixed week", yesNo, with(base, GoalPeriod{PeriodFixed, PeriodWeek, 1}), false},
		{"calendar 3 days", yesNo, with(base, GoalPeriod{PeriodCalendar, PeriodDay, 3}), false},
		{"count 0", yesNo, with(base, GoalPeriod{PeriodCalendar, PeriodWeek, 0}), false},
		{"count 100", yesNo, with(base, GoalPeriod{PeriodFixed, PeriodDay, 100}), false},
		{"untilMet 1 day", yesNo, with(base, GoalPeriod{PeriodUntilMet, PeriodDay, 1}), true},
		{"untilMet week", yesNo, with(base, GoalPeriod{PeriodUntilMet, PeriodWeek, 1}), true},
		{"untilMet 99 months", yesNo, with(base, GoalPeriod{PeriodUntilMet, PeriodMonth, 99}), true},
		{"untilMet year", yesNo, with(base, GoalPeriod{PeriodUntilMet, "year", 1}), false},
		{"untilMet count 100", yesNo, with(base, GoalPeriod{PeriodUntilMet, PeriodDay, 100}), false},
		{"untilMet exactly", yesNo, func() GoalVersion {
			v := with(base, GoalPeriod{PeriodUntilMet, PeriodDay, 10})
			v.Comparison = GoalExactly
			return v
		}(), true},
		{"untilMet at most", yesNo, func() GoalVersion {
			v := with(base, GoalPeriod{PeriodUntilMet, PeriodDay, 10})
			v.Comparison = GoalAtMost
			return v
		}(), false},
		{"untilMet between", yesNo, func() GoalVersion {
			v := with(base, GoalPeriod{PeriodUntilMet, PeriodDay, 10})
			v.Comparison, v.Value2 = GoalBetween, &two
			return v
		}(), false},
		{"untilMet sum", number, func() GoalVersion {
			v := with(base, GoalPeriod{PeriodUntilMet, PeriodWeek, 2})
			v.Aggregate = &sum
			return v
		}(), true},
		{"untilMet average", number, func() GoalVersion {
			v := with(base, GoalPeriod{PeriodUntilMet, PeriodWeek, 2})
			v.Aggregate = &average
			return v
		}(), false},
		{"rolling", yesNo, with(base, GoalPeriod{Type: "rolling"}), false},
		{"unknown comparison", yesNo, func() GoalVersion {
			v := with(base, GoalPeriod{PeriodCalendar, PeriodWeek, 1})
			v.Comparison = "nearly"
			return v
		}(), false},
		{"between without value2", yesNo, func() GoalVersion {
			v := with(base, GoalPeriod{PeriodCalendar, PeriodWeek, 1})
			v.Comparison = GoalBetween
			return v
		}(), false},
		{"value2 on at least", yesNo, func() GoalVersion {
			v := with(base, GoalPeriod{PeriodCalendar, PeriodWeek, 1})
			v.Value2 = &two
			return v
		}(), false},
		{"aggregate on yes/no", yesNo, func() GoalVersion {
			v := with(base, GoalPeriod{PeriodCalendar, PeriodWeek, 1})
			v.Aggregate = &sum
			return v
		}(), false},
		{"sum on a number", number, func() GoalVersion {
			v := with(base, GoalPeriod{PeriodCalendar, PeriodWeek, 1})
			v.Aggregate = &sum
			return v
		}(), true},
		{"options on a choice", choice, func() GoalVersion {
			v := with(base, GoalPeriod{PeriodCalendar, PeriodWeek, 1})
			v.Options = []int{1}
			return v
		}(), true},
		{"options on yes/no", yesNo, func() GoalVersion {
			v := with(base, GoalPeriod{PeriodCalendar, PeriodWeek, 1})
			v.Options = []int{1}
			return v
		}(), false},
		{"a newer track type", Track{Type: "future"}, with(base, GoalPeriod{PeriodCalendar, PeriodWeek, 1}), false},
	} {
		if got := tc.t.GoalReadable(tc.v); got != tc.want {
			t.Errorf("%s: %v", tc.name, got)
		}
	}
	if !SamePeriod(GoalPeriod{PeriodFixed, PeriodDay, 1}, GoalPeriod{PeriodCalendar, PeriodDay, 1}) {
		t.Error("1-day fixed and calendar differ")
	}
	for _, typ := range []string{PeriodCalendar, PeriodFixed} {
		if SamePeriod(GoalPeriod{PeriodUntilMet, PeriodDay, 1}, GoalPeriod{typ, PeriodDay, 1}) {
			t.Errorf("1-day untilMet and %s are the same", typ)
		}
	}
	if !SamePeriod(GoalPeriod{PeriodUntilMet, PeriodDay, 1}, GoalPeriod{PeriodUntilMet, PeriodDay, 1}) {
		t.Error("1-day untilMet differs from itself")
	}
	if SamePeriod(GoalPeriod{PeriodFixed, PeriodDay, 3}, GoalPeriod{PeriodFixed, PeriodDay, 2}) || SamePeriod(GoalPeriod{"rolling", PeriodWeek, 1}, GoalPeriod{PeriodCalendar, PeriodWeek, 1}) {
		t.Error("different periods are the same")
	}
}

func with(v GoalVersion, p GoalPeriod) GoalVersion { v.Period = p; return v }

func TestGoalCalls(t *testing.T) {
	s, c, _ := setup(t)
	ctx := context.Background()
	s.Today = "2026-12-09"
	s.Features["goalsUntilMet"] = false // as Tickbuddy 3.3; TestGoalPeriodType has it
	ex := s.AddTrack("Exercise", "boolean")
	run := s.AddNumber("Run", "km", 1, false)
	mood := s.AddChoice("Mood", true, "Bad", "OK", "Good")
	const goalsPath = "/ocs/v2.php/apps/tickbuddy/api/goals"

	// Create: JSON with period as an object, options as a list, a Number as a string
	g, err := c.CreateGoal(ctx, run, GoalFields{Comparison: GoalAtLeast, Value: " 20.5 ", Aggregate: GoalSum, Period: GoalPeriod{Unit: PeriodWeek, Count: 1}}, date(t, "2026-12-01"))
	if err != nil {
		t.Fatal(err)
	}
	if v := g.Versions[0]; g.TrackID != run || v.Value.Milli() != 20500 || v.Period.Type != PeriodCalendar || v.Since != date(t, "2026-12-01") {
		t.Errorf("created %+v", g)
	}
	bodies := s.LoggedBodies("/api/goals")
	if want := `{"aggregate":"sum","comparison":"atLeast","period":{"unit":"week","count":1},"since":"2026-12-01","trackId":` + itoa(run) + `,"value":"20.5"}`; bodies[0] != want {
		t.Errorf("body = %s\n want %s", bodies[0], want)
	}
	if _, err := c.CreateGoal(ctx, mood, GoalFields{Comparison: GoalAtLeast, Value: "2", Period: GoalPeriod{Unit: PeriodWeek, Count: 1}, Options: []int{3, 2}}, Date{}); err != nil {
		t.Fatal(err)
	}
	if b := s.LoggedBodies("/api/goals")[1]; !strings.Contains(b, `"options":[3,2]`) || !strings.Contains(b, `"value":2}`) || strings.Contains(b, "since") {
		t.Errorf("choice body = %s", b)
	}

	// 409 goalExists: ErrBadRequest with the server's message
	_, err = c.CreateGoal(ctx, run, GoalFields{Comparison: GoalAtLeast, Value: "1", Aggregate: GoalSum, Period: GoalPeriod{Unit: PeriodWeek, Count: 1}}, Date{})
	var e *Error
	if !errors.As(err, &e) || !errors.Is(err, ErrBadRequest) || e.Status != http.StatusConflict || e.Reason != "goalExists" || e.Message != "This track already has a goal" {
		t.Errorf("second goal: %#v", err)
	}
	// 400 with the server's message
	if _, err := c.CreateGoal(ctx, ex, GoalFields{Comparison: GoalAtLeast, Value: "8", Period: GoalPeriod{Unit: PeriodWeek, Count: 1}}, Date{}); !errors.Is(err, ErrBadRequest) || err.Error() != "Yes/No and Choice goals take a whole number of days, 0 to 7 per week" {
		t.Errorf("8 per week: %v", err)
	}

	// Add a version: the current one ends that day
	g, err = c.AddGoalVersion(ctx, g.ID, GoalFields{Comparison: GoalAtLeast, Value: "25", Aggregate: GoalSum, Period: GoalPeriod{Unit: PeriodWeek, Count: 1}}, Date{})
	if err != nil || len(g.Versions) != 2 || *g.Versions[0].Until != date(t, "2026-12-09") {
		t.Fatalf("add version: %+v %v", g, err)
	}
	if _, err := c.AddGoalVersion(ctx, g.ID, GoalFields{Comparison: GoalAtLeast, Value: "30", Aggregate: GoalSum, Period: GoalPeriod{Unit: PeriodWeek, Count: 1}}, Date{}); !errors.Is(err, ErrBadRequest) || err.Error() != "A new goal must start after 2026-12-09" {
		t.Errorf("same day again: %v", err)
	}

	// Fix: every field, no period type; end: until alone
	cur := g.Versions[1]
	g, err = c.FixGoalVersion(ctx, g.ID, cur.ID, GoalFields{Comparison: GoalAtMost, Value: "40", Aggregate: GoalSum, Period: GoalPeriod{Unit: PeriodWeek, Count: 2}})
	if err != nil || g.Versions[1].Comparison != GoalAtMost || g.Versions[1].Period.Count != 2 {
		t.Fatalf("fix: %+v %v", g, err)
	}
	if b := s.LoggedBodies("/versions/" + itoa(cur.ID)); !strings.Contains(b[0], `"period":{"unit":"week","count":2}`) || strings.Contains(b[0], "since") {
		t.Errorf("fix body = %s", b[0])
	}
	s.Today = "2026-12-12"
	g, err = c.EndGoalVersion(ctx, g.ID, cur.ID, date(t, "2026-12-12"))
	if err != nil || *g.Versions[1].Until != date(t, "2026-12-12") {
		t.Fatalf("end: %+v %v", g, err)
	}
	if b := s.LoggedBodies("/versions/" + itoa(cur.ID)); b[1] != `{"until":"2026-12-12"}` {
		t.Errorf("end body = %s", b[1])
	}

	// 404 goalNotFound isn't a missing track
	if _, err := c.EndGoalVersion(ctx, 999, 1, date(t, "2026-12-12")); !errors.Is(err, ErrGoalNotFound) || errors.Is(err, ErrTrackNotFound) {
		t.Errorf("missing goal: %v", err)
	}
	// Delete: 204, also when already gone
	if err := c.DeleteGoalVersion(ctx, g.ID, cur.ID); err != nil {
		t.Error(err)
	}
	if err := c.DeleteGoalVersion(ctx, g.ID, cur.ID); err != nil {
		t.Error(err)
	}

	// 423 on an archived track, Prefer or not
	s.Update(ex, func(tr *tickbuddytest.Track) { tr.ArchivedAt = "2026-12-01" })
	if _, err := c.CreateGoal(ctx, ex, GoalFields{Comparison: GoalAtLeast, Value: "3", Period: GoalPeriod{Unit: PeriodWeek, Count: 1}}, Date{}); !errors.Is(err, ErrReadOnly) {
		t.Errorf("archived: %v", err)
	}

	// Without the goals flag: nothing sent
	s2, c2, _ := setup(t)
	s2.Features["goals"] = false
	before := len(s2.Logged())
	_, e1 := c2.Goals(ctx, 0)
	_, e2 := c2.CreateGoal(ctx, 1, GoalFields{}, Date{})
	_, e3 := c2.AddGoalVersion(ctx, 1, GoalFields{}, Date{})
	_, e4 := c2.FixGoalVersion(ctx, 1, 1, GoalFields{})
	_, e5 := c2.EndGoalVersion(ctx, 1, 1, Date{})
	e6 := c2.DeleteGoalVersion(ctx, 1, 1)
	for i, err := range []error{e1, e2, e3, e4, e5, e6} {
		if !errors.Is(err, ErrNeedsNewerServer) {
			t.Errorf("call %d: %v", i+1, err)
		}
	}
	for _, r := range s2.Logged()[before:] {
		if strings.Contains(r, goalsPath) {
			t.Errorf("sent %s", r)
		}
	}
	// and the fields are gone
	s2.AddTrack("Exercise", "boolean")
	if tracks, _ := c2.Tracks(ctx, false); tracks[0].Goal != nil {
		t.Error("goal without the flag")
	}
}

// TestGoalPeriodType: period.type goes with every goal write on a server
// with goalsUntilMet, never on one without, where an untilMet goal isn't sent.
func TestGoalPeriodType(t *testing.T) {
	ctx := context.Background()
	untilMet := GoalPeriod{Type: PeriodUntilMet, Unit: PeriodDay, Count: 10}
	fields := func(p GoalPeriod) GoalFields {
		return GoalFields{Comparison: GoalAtLeast, Value: "1", Period: p}
	}
	for _, tc := range []struct {
		name     string
		flag     bool
		p        GoalPeriod
		want     string // the period sent
		wantType string // the period type stored by the fix
	}{
		{"week", true, GoalPeriod{Unit: PeriodWeek, Count: 1}, `{"type":"calendar","unit":"week","count":1}`, PeriodCalendar},
		{"3 months", true, GoalPeriod{Unit: PeriodMonth, Count: 3}, `{"type":"calendar","unit":"month","count":3}`, PeriodCalendar},
		{"1 day", true, GoalPeriod{Type: PeriodFixed, Unit: PeriodDay, Count: 1}, `{"type":"calendar","unit":"day","count":1}`, PeriodCalendar},
		{"3 days", true, GoalPeriod{Unit: PeriodDay, Count: 3}, `{"type":"fixed","unit":"day","count":3}`, PeriodFixed},
		{"until met", true, untilMet, `{"type":"untilMet","unit":"day","count":10}`, PeriodUntilMet},
		{"week, old server", false, GoalPeriod{Unit: PeriodWeek, Count: 1}, `{"unit":"week","count":1}`, PeriodCalendar},
		{"3 days, old server", false, GoalPeriod{Type: PeriodFixed, Unit: PeriodDay, Count: 3}, `{"unit":"day","count":3}`, PeriodFixed},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, c, _ := setup(t)
			s.Today = "2026-12-09"
			s.Features["goalsUntilMet"] = tc.flag
			ex := s.AddTrack("Exercise", "boolean")
			g, err := c.CreateGoal(ctx, ex, fields(tc.p), date(t, "2026-12-01"))
			if err != nil {
				t.Fatal(err)
			}
			if g, err = c.AddGoalVersion(ctx, g.ID, fields(tc.p), Date{}); err != nil {
				t.Fatal(err)
			}
			if tc.flag {
				// A fix replaces the stored type, untilMet included
				if g, err = c.FixGoalVersion(ctx, g.ID, g.Versions[1].ID, fields(untilMet)); err != nil || g.Versions[1].Period != untilMet {
					t.Fatalf("to untilMet: %+v %v", g, err)
				}
			}
			if g, err = c.FixGoalVersion(ctx, g.ID, g.Versions[1].ID, fields(tc.p)); err != nil || g.Versions[1].Period.Type != tc.wantType {
				t.Fatalf("fix: %+v %v", g, err)
			}
			fixes := s.LoggedBodies("/versions/" + itoa(g.Versions[1].ID))
			bodies := append(s.LoggedBodies("/api/goals"), s.LoggedBodies("/versions")...)
			bodies = append(bodies, fixes[len(fixes)-1])
			if len(bodies) != 3 {
				t.Fatalf("bodies = %q", bodies)
			}
			for _, b := range bodies {
				if !strings.Contains(b, `"period":`+tc.want) {
					t.Errorf("body = %s, want period %s", b, tc.want)
				}
			}
		})
	}

	s, c, _ := setup(t)
	s.Features["goalsUntilMet"] = false
	_, e1 := c.CreateGoal(ctx, 1, fields(untilMet), Date{})
	_, e2 := c.AddGoalVersion(ctx, 1, fields(untilMet), Date{})
	_, e3 := c.FixGoalVersion(ctx, 1, 1, fields(untilMet))
	for i, err := range []error{e1, e2, e3} {
		var fe *FeatureError
		if !errors.As(err, &fe) || fe.Feature != FeatureGoalsUntilMet {
			t.Errorf("call %d: %v", i+1, err)
		}
	}
	for _, r := range s.Logged() {
		if strings.Contains(r, "/api/goals") {
			t.Errorf("sent %s", r)
		}
	}
}

func itoa(n int) string { b, _ := json.Marshal(n); return string(b) }
