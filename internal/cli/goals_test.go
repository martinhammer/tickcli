// SPDX-License-Identifier: GPL-3.0-or-later

package cli

import (
	"encoding/json"
	"strings"
	"testing"
)

// week is the calendar week period, 1 week.
var week = map[string]any{"type": "calendar", "unit": "week", "count": 1}

func goalVersion(id int, comparison string, value, value2, aggregate any, period map[string]any, options any, since string, until any) map[string]any {
	return map[string]any{
		"id": id, "comparison": comparison, "value": value, "value2": value2, "aggregate": aggregate,
		"period": period, "options": options, "since": since, "until": until,
	}
}

func run(isStreak bool, length int, from, to string) map[string]any {
	return map[string]any{"isStreak": isStreak, "length": length, "from": from, "to": to}
}

// goalStats is a goal's entry in the stats, in the open week 12 to 18 Oct.
func goalStats(goalID, versionID int, progress, state, remaining any, daysLeft int, atStart bool, current, longest any, met, evaluated int, versions ...map[string]any) map[string]any {
	if versions == nil {
		versions = []map[string]any{{"id": versionID, "periodsMet": met, "periodsEvaluated": evaluated}}
	}
	return map[string]any{
		"goalId": goalID, "versionId": versionID, "period": map[string]any{"from": "2026-10-12", "to": "2026-10-18"},
		"progress": progress, "state": state, "remaining": remaining, "daysLeft": daysLeft, "neededAtDayStart": atStart,
		"current": current, "longestStreak": longest, "periodsMet": met, "periodsEvaluated": evaluated, "versions": versions,
	}
}

// setGoalStats puts a track's goal entries in its canned stats.
func (e *env) setGoalStats(track string, entries ...map[string]any) {
	st := e.srv.Stats[e.ids[track]]
	if st == nil {
		st = map[string]any{}
		e.srv.Stats[e.ids[track]] = st
	}
	st["goals"] = entries
}

// goals gives seed's and numbers' tracks goals of each kind, on Sun 18 Oct
// 2026, with the stats the server would answer:
//   - Exercise: at least 3 times per week, met (6 this week), an earlier
//     goal of 2 times per week
//   - Made someone smile: at least 3 times per week, needed today
//   - Cups of coffee: at most 30 per week, under the limit
//   - Nightly backup: daily, met today, needed when the day began
//   - Run: at least 100 km in total per week, needed today
//   - Weight: between 70 and 72 on average per week, in progress
//   - Mum's mood: at least 5 times "Excited" or "Happy" per week, can't be met
//   - Diary (private): at least 2 times per 3 days, ending Monday
//   - Old habit (archived): at least 4 times per week
//   - Morning exercise: an ended goal, so none current
//   - Pain: a "rolling" period, read-only
//   - Sleep, of a newer type: a goal
//
// Greenhouse low has no goal.
func (e *env) goals() *env {
	s := e.srv
	s.Today = "2026-10-18"
	e.ids["sleep"] = s.AddTrack("Sleep", "future")
	day := map[string]any{"type": "calendar", "unit": "day", "count": 1}

	s.AddGoal(e.ids["ex"],
		goalVersion(10, "atLeast", 2, nil, nil, week, nil, "2026-07-06", "2026-08-31"),
		goalVersion(11, "atLeast", 3, nil, nil, week, nil, "2026-08-31", nil))
	e.setGoalStats("ex", goalStats(1, 11, 6, "met", 0, 1, false, run(true, 3, "2026-09-28", "2026-10-18"), run(true, 6, "2026-07-06", "2026-08-16"), 9, 13,
		map[string]any{"id": 10, "periodsMet": 6, "periodsEvaluated": 8}, map[string]any{"id": 11, "periodsMet": 3, "periodsEvaluated": 5}))

	s.AddGoal(e.ids["smile"], goalVersion(20, "atLeast", 3, nil, nil, week, nil, "2026-09-01", nil))
	e.setGoalStats("smile", goalStats(2, 20, 2, "neededToday", 1, 1, true, run(true, 2, "2026-09-28", "2026-10-11"), run(true, 2, "2026-09-28", "2026-10-11"), 4, 6))

	s.AddGoal(e.ids["coffee"], goalVersion(30, "atMost", 30, nil, nil, week, nil, "2026-09-01", nil))
	e.setGoalStats("coffee", goalStats(3, 30, 26, "onTrack", 4, 1, false, run(true, 4, "2026-09-21", "2026-10-18"), run(true, 4, "2026-09-21", "2026-10-18"), 5, 6))

	s.AddGoal(e.ids["backup"], goalVersion(40, "atLeast", 1, nil, nil, day, nil, "2026-10-01", nil))
	e.setGoalStats("backup", map[string]any{
		"goalId": 4, "versionId": 40, "period": map[string]any{"from": "2026-10-18", "to": "2026-10-18"},
		"progress": 1, "state": "met", "remaining": 0, "daysLeft": 1, "neededAtDayStart": true,
		"current": run(true, 12, "2026-10-07", "2026-10-18"), "longestStreak": run(true, 12, "2026-10-07", "2026-10-18"),
		"periodsMet": 15, "periodsEvaluated": 17, "versions": []any{map[string]any{"id": 40, "periodsMet": 15, "periodsEvaluated": 17}},
	})

	s.AddGoal(e.ids["run"], goalVersion(50, "atLeast", 100, nil, "sum", week, nil, "2026-09-01", nil))
	e.setGoalStats("run", goalStats(5, 50, 87.45, "neededToday", 12.55, 1, true, nil, run(true, 2, "2026-09-07", "2026-09-20"), 2, 6))

	s.AddGoal(e.ids["weight"], goalVersion(60, "between", 70, 72, "average", week, nil, "2026-10-01", nil))
	e.setGoalStats("weight", goalStats(6, 60, 72.5, "inProgress", nil, 1, false, run(false, 1, "2026-10-05", "2026-10-11"), nil, 0, 1))

	s.AddGoal(e.ids["mood"], goalVersion(70, "atLeast", 5, nil, nil, week, []int{1, 2}, "2026-09-01", nil))
	e.setGoalStats("mood", goalStats(7, 70, 2, "cantBeMet", 3, 1, true, run(false, 2, "2026-09-28", "2026-10-11"), run(true, 1, "2026-09-14", "2026-09-20"), 2, 6))

	s.AddGoal(e.ids["diary"], goalVersion(80, "atLeast", 2, nil, nil, map[string]any{"type": "fixed", "unit": "day", "count": 3}, nil, "2026-10-02", nil))
	e.setGoalStats("diary", map[string]any{
		"goalId": 8, "versionId": 80, "period": map[string]any{"from": "2026-10-17", "to": "2026-10-19"},
		"progress": 1, "state": "onTrack", "remaining": 1, "daysLeft": 2, "neededAtDayStart": false,
		"current": run(true, 2, "2026-10-11", "2026-10-16"), "longestStreak": run(true, 2, "2026-10-11", "2026-10-16"),
		"periodsMet": 4, "periodsEvaluated": 5, "versions": []any{map[string]any{"id": 80, "periodsMet": 4, "periodsEvaluated": 5}},
	})

	s.AddGoal(e.ids["old"], goalVersion(90, "atLeast", 4, nil, nil, week, nil, "2026-06-01", nil))
	e.setGoalStats("old", map[string]any{
		"goalId": 9, "versionId": 90, "period": map[string]any{"from": "2026-08-31", "to": "2026-09-06"},
		"progress": 0, "state": "noEntries", "remaining": 4, "daysLeft": 0, "neededAtDayStart": false,
		"current": run(false, 1, "2026-08-24", "2026-08-30"), "longestStreak": run(true, 5, "2026-06-01", "2026-07-05"),
		"periodsMet": 9, "periodsEvaluated": 13, "versions": []any{map[string]any{"id": 90, "periodsMet": 9, "periodsEvaluated": 13}},
	})

	s.AddGoal(e.ids["morning"], goalVersion(95, "atLeast", 2, nil, nil, week, []int{1}, "2026-08-03", "2026-10-05"))
	e.setGoalStats("morning", map[string]any{
		"goalId": 10, "versionId": nil, "period": nil, "progress": nil, "state": nil, "remaining": nil, "daysLeft": nil,
		"neededAtDayStart": false, "current": nil, "longestStreak": run(true, 3, "2026-08-03", "2026-08-23"),
		"periodsMet": 5, "periodsEvaluated": 9, "versions": []any{map[string]any{"id": 95, "periodsMet": 5, "periodsEvaluated": 9}},
	})

	s.AddGoal(e.ids["pain"], map[string]any{"id": 96, "comparison": "atMost", "value": 1, "period": map[string]any{"type": "rolling", "window": "P7D"}, "since": "2026-10-01"})
	e.setGoalStats("pain", map[string]any{"goalId": 11, "versionId": 96, "state": "someNewState", "progress": 3, "neededAtDayStart": true, "periodsMet": 0, "periodsEvaluated": 0})

	s.AddGoal(e.ids["sleep"], goalVersion(97, "atLeast", 7, nil, nil, week, nil, "2026-10-01", nil))
	e.setGoalStats("sleep", goalStats(12, 97, 6, "neededToday", 1, 1, true, nil, nil, 0, 1))
	return e
}

// TestGoalsGolden: every view that shows goals, in all three modes.
func TestGoalsGolden(t *testing.T) {
	cmds := map[string][]string{
		"goals-today":           {},
		"goals-today-yesterday": {"-d", "yesterday", "--private"},
		"goals-stats-ex":        {"stats", "Exercise"},
		"goals-stats-ex-year":   {"stats", "Exercise", "--year", "2025"},
		"goals-stats-smile":     {"stats", "Made someone smile"},
		"goals-stats-diary":     {"stats", "Diary"},
		"goals-tracks":          {"tracks", "--private", "--archived"},
		"goals-week":            {"week"},
		"goals-list":            {"goals"},
		"goals-list-all":        {"goals", "--private", "--archived"},
		"goals-needed":          {"goals", "--needed"},
		"goals-needed-at-start": {"goals", "--needed-at-start"},
		"goals-tab-ex":          {"goals", "Exercise"},
		"goals-tab-morning":     {"goals", "Morning exercise"},
		"goals-tab-low":         {"goals", "Greenhouse low"},
		"goals-tab-pain":        {"goals", "Pain"},
		"goals-tab-mood":        {"goals", "Mum's mood"},
	}
	for name, args := range cmds {
		for _, m := range []string{"pretty", "plain", "json"} {
			t.Run(name+"-"+m, func(t *testing.T) {
				e := newEnv(t).seed().numbers().goals()
				a := args
				if m == "json" {
					a = append(append([]string{}, args...), "--json")
				}
				r := e.run(m == "pretty", "", a...)
				if r.code != 0 {
					t.Fatalf("exit %d: %s", r.code, r.stderr)
				}
				if m == "json" && !json.Valid([]byte(r.stdout)) {
					t.Errorf("invalid JSON: %s", r.stdout)
				}
				golden(t, name+"-"+m, r.stdout)
			})
		}
	}
}

// certain changes goals' stats to what a server that calls a goal met once it
// is certain (Tickbuddy's "met when certain" fix) answers on Sun 18 Oct, the
// last day of the week, with today's values in:
//   - Cups of coffee: at most 30 per week, met before the week ends
//   - Run: at least 100 km in total per week, 87.4 with the last day's
//     value in, can't be met (12.6 km below target)
//   - Weight: between 70 and 72 on average per week, 71.2 with the last
//     day's value in, met
func (e *env) certain() *env {
	e.setGoalStats("coffee", goalStats(3, 30, 26, "met", 0, 1, false, run(true, 5, "2026-09-14", "2026-10-18"), run(true, 5, "2026-09-14", "2026-10-18"), 5, 6))
	e.setGoalStats("run", goalStats(5, 50, 87.4, "cantBeMet", 12.6, 0, true, nil, run(true, 2, "2026-09-07", "2026-09-20"), 2, 6))
	e.setGoalStats("weight", goalStats(6, 60, 71.2, "met", nil, 0, false, run(true, 1, "2026-10-12", "2026-10-18"), run(true, 1, "2026-10-12", "2026-10-18"), 0, 1))
	return e
}

// TestGoalsCertainGolden: goals met or missed before their period ends read
// in every view that shows them.
func TestGoalsCertainGolden(t *testing.T) {
	cmds := map[string][]string{
		"goals-certain-today":      {},
		"goals-certain-list":       {"goals"},
		"goals-certain-stats-run":  {"stats", "Run"},
		"goals-certain-tab-coffee": {"goals", "Cups of coffee"},
	}
	for name, args := range cmds {
		for _, m := range []string{"pretty", "plain", "json"} {
			t.Run(name+"-"+m, func(t *testing.T) {
				e := newEnv(t).seed().numbers().goals().certain()
				a := args
				if m == "json" {
					a = append(append([]string{}, args...), "--json")
				}
				r := e.run(m == "pretty", "", a...)
				if r.code != 0 {
					t.Fatalf("exit %d: %s", r.code, r.stderr)
				}
				if m == "json" && !json.Valid([]byte(r.stdout)) {
					t.Errorf("invalid JSON: %s", r.stdout)
				}
				golden(t, name+"-"+m, r.stdout)
			})
		}
	}
}

// untilMet changes two goals to ones whose next period starts when they're
// met, on Sun 18 Oct 2026:
//   - Made someone smile: at least 1 time within 10 days, 3 days overdue
//   - Nightly backup: at least 1 time within a week, reached today, 2 days
//     late
func (e *env) untilMet() *env {
	within := func(unit string, count int) map[string]any {
		return map[string]any{"type": "untilMet", "unit": unit, "count": count}
	}
	e.srv.Goals[1].Versions[0] = goalVersion(20, "atLeast", 1, nil, nil, within("day", 10), nil, "2026-09-01", nil)
	e.srv.Goals[1].Versions[0]["goalId"] = 2
	smile := goalStats(2, 20, 0, "overdue", 1, 0, true, run(false, 1, "2026-10-06", "2026-10-18"), run(true, 3, "2026-09-01", "2026-10-05"), 3, 4)
	smile["period"] = map[string]any{"from": "2026-10-06", "to": "2026-10-15"}
	e.setGoalStats("smile", smile)

	e.srv.Goals[3].Versions[0] = goalVersion(40, "atLeast", 1, nil, nil, within("week", 1), nil, "2026-10-01", nil)
	e.srv.Goals[3].Versions[0]["goalId"] = 4
	backup := goalStats(4, 40, 1, "reachedLate", nil, 0, true, run(false, 1, "2026-10-10", "2026-10-18"), run(true, 2, "2026-10-01", "2026-10-09"), 2, 2)
	backup["period"] = map[string]any{"from": "2026-10-10", "to": "2026-10-16"}
	e.setGoalStats("backup", backup)
	return e
}

// TestGoalsUntilMetGolden: goals that wait until they're met read in every
// view that shows them.
func TestGoalsUntilMetGolden(t *testing.T) {
	cmds := map[string][]string{
		"goals-untilmet-today":           {},
		"goals-untilmet-list":            {"goals"},
		"goals-untilmet-needed":          {"goals", "--needed"},
		"goals-untilmet-needed-at-start": {"goals", "--needed-at-start"},
		"goals-untilmet-tab-smile":       {"goals", "Made someone smile"},
		"goals-untilmet-stats-smile":     {"stats", "Made someone smile"},
		"goals-untilmet-tracks":          {"tracks"},
		"goals-untilmet-week":            {"week"},
	}
	for name, args := range cmds {
		for _, m := range []string{"pretty", "plain", "json"} {
			t.Run(name+"-"+m, func(t *testing.T) {
				e := newEnv(t).seed().numbers().goals().untilMet()
				a := args
				if m == "json" {
					a = append(append([]string{}, args...), "--json")
				}
				r := e.run(m == "pretty", "", a...)
				if r.code != 0 {
					t.Fatalf("exit %d: %s", r.code, r.stderr)
				}
				if m == "json" && !json.Valid([]byte(r.stdout)) {
					t.Errorf("invalid JSON: %s", r.stdout)
				}
				golden(t, name+"-"+m, r.stdout)
			})
		}
	}
}

// TestGoalsOverdueColour: an overdue goal stands out as "Needed today" does;
// one reached late today doesn't.
func TestGoalsOverdueColour(t *testing.T) {
	e := newEnv(t).seed().numbers().goals().untilMet()
	delete(e.env, "NO_COLOR")
	want := "\x1b[2m◎ At least 1 time within 10 days · 0 of 1 this period · \x1b[0m\x1b[1m3 days overdue\x1b[0m\x1b[2m · 1-period goal break\x1b[0m"
	for _, args := range [][]string{{}, {"goals"}, {"goals", "--needed"}} {
		if r := e.run(true, "", args...); !strings.Contains(r.stdout, want) {
			t.Errorf("%v: %q", args, r.stdout)
		}
	}
	r := e.run(true, "", "week")
	if !strings.Contains(r.stdout, "Made someone smile \x1b[1m◎\x1b[0m") || !strings.Contains(r.stdout, "Nightly backup\x1b[2m ◎\x1b[0m") {
		t.Errorf("%q", r.stdout)
	}
}

// TestGoalsWithoutUntilMet: status names goalsUntilMet when it's missing;
// nothing else changes.
func TestGoalsWithoutUntilMet(t *testing.T) {
	e := newEnv(t).seed().numbers().goals()
	with := e.run(true, "", "goals").stdout
	e.srv.Features["goalsUntilMet"] = false
	if r := e.run(true, "", "goals"); r.code != 0 || r.stdout != with {
		t.Errorf("goals: %+v", r)
	}
	if r := e.run(false, "", "status"); !strings.Contains(r.stdout, "missingFeatures\tgoalsUntilMet\n") {
		t.Errorf("status: %s", r.stdout)
	}
	if r := e.run(true, "", "status"); !strings.Contains(r.stdout, "This server lacks goalsUntilMet; goals can't have their next period start when they're met.") {
		t.Errorf("status: %s", r.stdout)
	}
}

// TestGoalsUnchanged: plain and JSON output of the today view are byte for
// byte as without goals, and read no stats.
func TestGoalsUnchanged(t *testing.T) {
	for _, args := range [][]string{{}, {"--json"}, {"-d", "yesterday", "--json"}} {
		before := newEnv(t).seed().numbers()
		before.srv.AddTrack("Sleep", "future")
		after := newEnv(t).seed().numbers().goals()
		want, got := before.run(false, "", args...), after.run(false, "", args...)
		if got.stdout != want.stdout || got.code != 0 {
			t.Errorf("%v:\n%s\nwant\n%s", args, got.stdout, want.stdout)
		}
		if len(after.srv.StatsQueries) != 0 {
			t.Errorf("%v: read stats", args)
		}
	}
}

// TestGoalsStatsRead: the today view reads stats once, as of the real
// today, only when a listed track has a goal.
func TestGoalsStatsRead(t *testing.T) {
	e := newEnv(t).seed()
	if r := e.run(true, "", "-d", "yesterday"); r.code != 0 || len(e.srv.StatsQueries) != 0 {
		t.Errorf("no goals: %d stats reads", len(e.srv.StatsQueries))
	}

	e = newEnv(t).seed().numbers().goals()
	r := e.run(true, "", "-d", "yesterday")
	if len(e.srv.StatsQueries) != 1 || e.srv.StatsQueries[0].Get("today") != "2026-10-18" || e.srv.StatsQueries[0].Has("includeArchived") {
		t.Errorf("stats reads %v", e.srv.StatsQueries)
	}
	if !strings.Contains(r.stdout, "Made someone smile\n") || !strings.Contains(r.stdout, "  ◎ At least 3 times per week · 2 of 3 this week · Needed today") {
		t.Errorf("goal line:\n%s", r.stdout)
	}
	e.run(true, "", "--archived")
	if q := e.srv.StatsQueries[1]; q.Get("includeArchived") != "true" {
		t.Errorf("--archived: %v", q)
	}

	// Only the goal tracks are private: no stats read without --private
	e = newEnv(t).seed()
	e.srv.Today = "2026-10-18"
	e.srv.AddGoal(e.ids["diary"], goalVersion(1, "atLeast", 1, nil, nil, week, nil, "2026-10-01", nil))
	e.run(true, "")
	if len(e.srv.StatsQueries) != 0 {
		t.Errorf("read stats for a hidden track")
	}

	// A goal track without its entry shows the sentence alone
	e = newEnv(t).seed().numbers().goals()
	delete(e.srv.Stats[e.ids["smile"]], "goals")
	r = e.run(true, "")
	if !strings.Contains(r.stdout, "Made someone smile\n") || !strings.Contains(r.stdout, "  ◎ At least 3 times per week\n") {
		t.Errorf("without its entry:\n%s", r.stdout)
	}
}

func TestGoalsUsage(t *testing.T) {
	for _, tc := range []struct {
		args []string
		code int
		err  string
	}{
		{[]string{"goals", "--needed", "--needed-at-start"}, 2, "not both"},
		{[]string{"goals", "Exercise", "--needed"}, 2, "leave out the track"},
		{[]string{"goals", "Exercise", "--needed-at-start"}, 2, "leave out the track"},
		{[]string{"goals", "a", "b"}, 2, "wrong number of arguments"},
		{[]string{"goals", "Nope"}, 4, ""},
	} {
		e := newEnv(t).seed().numbers().goals()
		r := e.run(false, "", tc.args...)
		if r.code != tc.code || !strings.Contains(r.stderr, tc.err) {
			t.Errorf("%v: exit %d, %s", tc.args, r.code, r.stderr)
		}
	}
}

// TestGoalsEmpty: the web's empty states, exit 0.
func TestGoalsEmpty(t *testing.T) {
	e := newEnv(t).seed()
	if r := e.run(true, "", "goals"); r.code != 0 || r.stdout != "No tracks with goals.\n" {
		t.Errorf("%+v", r)
	}
	if r := e.run(true, "", "goals", "--needed"); r.code != 0 || r.stdout != "No tracks with goals.\n" {
		t.Errorf("%+v", r)
	}
	if len(e.srv.StatsQueries) != 0 {
		t.Error("read stats without goal tracks")
	}
	if r := e.run(false, "", "goals", "--json"); r.code != 0 || r.stdout != "[]\n" {
		t.Errorf("%+v", r)
	}
	if r := e.run(true, "", "goals", "Exercise"); r.code != 0 || r.stdout != "Exercise\n  No goal yet\n" {
		t.Errorf("%+v", r)
	}

	e = newEnv(t).seed().numbers().goals()
	e.srv.Stats[e.ids["smile"]]["goals"] = []any{}
	e.srv.Stats[e.ids["sleep"]]["goals"] = []any{}
	e.srv.Stats[e.ids["run"]]["goals"] = []any{}
	if r := e.run(true, "", "goals", "--needed"); r.code != 0 || r.stdout != "No goals need a tick today.\n" {
		t.Errorf("%+v", r)
	}
}

// TestGoalsOldServer: without the goals flag, nothing changes and goals
// needs a newer server.
func TestGoalsOldServer(t *testing.T) {
	e := newEnv(t).seed().numbers().goals()
	e.srv.Features["goals"] = false
	plain := newEnv(t).seed().numbers()
	plain.srv.AddTrack("Sleep", "future")
	for _, args := range [][]string{{}, {"tracks"}, {"week"}, {"stats", "Exercise"}} {
		got, want := e.run(true, "", args...), plain.run(true, "", args...)
		if got.stdout != want.stdout {
			t.Errorf("%v:\n%s\nwant\n%s", args, got.stdout, want.stdout)
		}
	}
	r := e.run(false, "", "goals")
	if r.code != 1 || !strings.Contains(r.stderr, "goals") {
		t.Errorf("goals: %+v", r)
	}
	r = e.run(false, "", "status")
	if !strings.Contains(r.stdout, "missingFeatures\tgoals") {
		t.Errorf("status: %s", r.stdout)
	}
	r = e.run(true, "", "status")
	if !strings.Contains(r.stdout, "This server lacks goals; goals aren't shown.") {
		t.Errorf("status: %s", r.stdout)
	}
	for _, q := range e.srv.Logged() {
		if strings.Contains(q, "/goals") {
			t.Errorf("sent %s", q)
		}
	}
}

// TestGoalsColour: "Needed today" in bold, the rest of the line dimmed;
// plain text with NO_COLOR.
func TestGoalsColour(t *testing.T) {
	e := newEnv(t).seed().numbers().goals()
	delete(e.env, "NO_COLOR")
	r := e.run(true, "", "goals", "--needed")
	want := "\x1b[2m◎ At least 3 times per week · 2 of 3 this week · \x1b[0m\x1b[1mNeeded today\x1b[0m\x1b[2m · 2-week goal streak\x1b[0m"
	if !strings.Contains(r.stdout, want) {
		t.Errorf("%q", r.stdout)
	}
	r = e.run(true, "", "week")
	if !strings.Contains(r.stdout, "Made someone smile \x1b[1m◎\x1b[0m") || !strings.Contains(r.stdout, "Exercise\x1b[2m ◎\x1b[0m ") {
		t.Errorf("%q", r.stdout)
	}
	e.env["NO_COLOR"] = "1"
	if r := e.run(true, "", "goals", "--needed"); strings.Contains(r.stdout, "\x1b") {
		t.Errorf("%q", r.stdout)
	}
}

// TestGoalsJSONExact: amounts pass through --json as the server sent them,
// never through a float.
func TestGoalsJSONExact(t *testing.T) {
	e := newEnv(t).seed().numbers()
	e.srv.Today = "2026-10-18"
	big := json.Number("6643777781919.125")
	e.srv.AddGoal(e.ids["run"], goalVersion(1, "atLeast", big, nil, "sum", week, nil, "2026-10-01", nil))
	e.setGoalStats("run", goalStats(1, 1, big, "onTrack", json.Number("0.001"), 1, false, nil, nil, 0, 0))
	for _, args := range [][]string{{"goals", "--json"}, {"goals", "Run", "--json"}, {"stats", "Run", "--json"}, {"tracks", "--json"}} {
		r := e.run(false, "", args...)
		if !strings.Contains(r.stdout, `"value":6643777781919.125`) && !strings.Contains(r.stdout, `"progress":6643777781919.125`) {
			t.Errorf("%v: %s", args, r.stdout)
		}
	}
	r := e.run(false, "", "goals")
	if !strings.Contains(r.stdout, "\t6643777781919.1\t0.0\t") {
		t.Errorf("plain: %q", r.stdout)
	}
}

// TestGoalsNeededUnreadable: a goal Tickcli can't read (Pain's "rolling"
// period) is listed by --needed when the server says it's needed today,
// read-only: no words in pretty output, the state field empty in plain.
func TestGoalsNeededUnreadable(t *testing.T) {
	e := newEnv(t).seed().numbers().goals()
	e.srv.Stats[e.ids["pain"]]["goals"] = []any{map[string]any{"goalId": 11, "versionId": 96, "state": "neededToday", "progress": 3, "neededAtDayStart": true, "periodsMet": 0, "periodsEvaluated": 0}}

	r := e.run(true, "", "goals", "--needed")
	if !strings.Contains(r.stdout, "Pain                ◎ Goal: Tickcli update required\n") {
		t.Errorf("pretty:\n%s", r.stdout)
	}
	r = e.run(false, "", "goals", "--needed")
	if !strings.Contains(r.stdout, "Pain\t\t\t3\t") {
		t.Errorf("plain: %q", r.stdout)
	}
	r = e.run(false, "", "goals", "--needed", "--json")
	var list []map[string]any
	if err := json.Unmarshal([]byte(r.stdout), &list); err != nil {
		t.Fatal(err)
	}
	for _, g := range list {
		if g["track"] != "Pain" {
			continue
		}
		if _, ok := g["sentence"]; ok || g["stats"].(map[string]any)["state"] != "neededToday" {
			t.Errorf("json: %v", g)
		}
		return
	}
	t.Errorf("json without Pain: %s", r.stdout)
}
