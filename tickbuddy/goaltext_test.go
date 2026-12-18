// SPDX-License-Identifier: GPL-3.0-or-later

package tickbuddy

import (
	"encoding/json"
	"os"
	"testing"
)

// fixtureCase is one case of testdata/goal-texts.json, a copy of Tickbuddy's
// tests/fixtures/goal-texts.json, which the web's own tests prove.
type fixtureCase struct {
	Name    string          `json:"name"`
	Today   string          `json:"today"`
	Locale  string          `json:"locale"`
	Track   json.RawMessage `json:"track"`
	Version json.RawMessage `json:"version"`
	Stats   json.RawMessage `json:"stats"`
	Expect  struct {
		Sentence, Progress, State, Streak, Line, Summary, ThisPeriod *string
	} `json:"expect"`
}

// TestGoalTextFixture checks every case of the shared fixture, the track,
// version and stats read by the package's own decoding. The texts here are
// always British, so cases of another locale are left out.
func TestGoalTextFixture(t *testing.T) {
	b, err := os.ReadFile("testdata/goal-texts.json")
	if err != nil {
		t.Fatal(err)
	}
	var f struct {
		Source string        `json:"source"`
		Cases  []fixtureCase `json:"cases"`
	}
	if err := json.Unmarshal(b, &f); err != nil {
		t.Fatal(err)
	}
	if len(f.Cases) < 130 || f.Source == "" {
		t.Fatalf("%d cases, source %q", len(f.Cases), f.Source)
	}
	for _, c := range f.Cases {
		if c.Locale != "" && c.Locale != "en-GB" {
			continue
		}
		t.Run(c.Name, func(t *testing.T) {
			var tr Track
			var v GoalVersion
			if err := json.Unmarshal(c.Track, &tr); err != nil {
				t.Fatal(err)
			}
			if err := json.Unmarshal(c.Version, &v); err != nil {
				t.Fatal(err)
			}
			today, err := ParseDate(c.Today, Date{})
			if err != nil {
				t.Fatal(err)
			}
			if !tr.GoalReadable(v) {
				t.Fatalf("not readable: %s", c.Version)
			}
			check := func(what string, want *string, got string) {
				t.Helper()
				if want != nil && got != *want {
					t.Errorf("%s = %q\n want %q", what, got, *want)
				}
			}
			check("sentence", c.Expect.Sentence, GoalSentence(tr, v))
			if string(c.Stats) == "null" || c.Stats == nil {
				return
			}
			var s GoalStats
			if err := json.Unmarshal(c.Stats, &s); err != nil {
				t.Fatal(err)
			}
			parts := GoalLine(tr, v, s, today)
			check("progress", c.Expect.Progress, parts.Progress)
			check("state", c.Expect.State, parts.State)
			check("streak", c.Expect.Streak, parts.Streak)
			check("line", c.Expect.Line, parts.Text())
			check("summary", c.Expect.Summary, GoalSummary(tr, v, s, today))
			if s.Period != nil {
				check("thisPeriod", c.Expect.ThisPeriod, ThisPeriodText(v.Period, *s.Period, today))
			}
			if parts.Needed != (s.StateIs(GoalNeededToday) || s.StateIs(GoalOverdue)) {
				t.Errorf("needed = %v", parts.Needed)
			}
		})
	}
}

func version(t *testing.T, js string) GoalVersion {
	t.Helper()
	var v GoalVersion
	if err := json.Unmarshal([]byte(js), &v); err != nil {
		t.Fatal(err)
	}
	return v
}

func date(t *testing.T, s string) Date {
	t.Helper()
	d, err := ParseDate(s, Date{})
	if err != nil {
		t.Fatal(err)
	}
	return d
}

// TestGoalTextsGoOnly: what the fixture leaves to each client.
func TestGoalTextsGoOnly(t *testing.T) {
	counter := Track{Type: TypeCounter}
	// No grouping, where the web writes 10,000
	v := version(t, `{"comparison":"atLeast","value":10000,"value2":null,"aggregate":null,"period":{"type":"calendar","unit":"day","count":1},"options":null,"since":"2026-12-01","until":null}`)
	if got := GoalSentence(counter, v); got != "At least 10000 per day" {
		t.Errorf("sentence = %q", got)
	}
	kg := Track{Type: TypeNumber, Unit: "kg", DecimalPlaces: 1}
	v = version(t, `{"comparison":"atMost","value":12000.5,"value2":null,"aggregate":"sum","period":{"type":"calendar","unit":"week","count":1},"options":null,"since":"2026-12-01","until":null}`)
	if got := GoalSentence(kg, v); got != "At most 12000.5 kg in total per week" {
		t.Errorf("sentence = %q", got)
	}

	week, twoWeeks := GoalPeriod{PeriodCalendar, PeriodWeek, 1}, GoalPeriod{PeriodCalendar, PeriodWeek, 2}
	for _, tc := range []struct {
		s    GoalVersionStats
		p    GoalPeriod
		want string
	}{
		{GoalVersionStats{PeriodsMet: 3, PeriodsEvaluated: 4}, week, "3 of 4 weeks met"},
		{GoalVersionStats{PeriodsMet: 3, PeriodsEvaluated: 4}, twoWeeks, "3 of 4 periods met"},
		{GoalVersionStats{PeriodsMet: 1, PeriodsEvaluated: 1}, week, "met"},
		{GoalVersionStats{PeriodsMet: 0, PeriodsEvaluated: 1}, week, "missed"},
		{GoalVersionStats{}, week, "not evaluated"},
		{GoalVersionStats{PeriodsMet: 5, PeriodsEvaluated: 7}, GoalPeriod{PeriodUntilMet, PeriodWeek, 1}, "5 of 7 periods met"},
		{GoalVersionStats{PeriodsMet: 2, PeriodsEvaluated: 5}, GoalPeriod{PeriodCalendar, PeriodMonth, 1}, "2 of 5 months met"},
	} {
		if got := VersionResultText(tc.s, tc.p); got != tc.want {
			t.Errorf("VersionResultText(%+v) = %q, want %q", tc.s, got, tc.want)
		}
	}

	for p, want := range map[GoalPeriod]string{week: "Weeks met", {PeriodCalendar, PeriodDay, 1}: "Days met", {PeriodCalendar, PeriodMonth, 1}: "Months met", twoWeeks: "Periods met", {PeriodFixed, PeriodDay, 3}: "Periods met", {PeriodUntilMet, PeriodDay, 1}: "Periods met"} {
		if got := MetLabel(p); got != want {
			t.Errorf("MetLabel(%v) = %q", p, got)
		}
	}
	if got := GoalStreakText(&Run{IsStreak: true, Length: 3}, twoWeeks); got != "6-week goal streak" {
		t.Errorf("streak = %q", got)
	}
	if got := GoalRunLength(Run{Length: 4}, GoalPeriod{PeriodFixed, PeriodDay, 3}); got != "12 days" {
		t.Errorf("run length = %q", got)
	}
	if got := GoalRunLength(Run{Length: 1}, week); got != "1 week" {
		t.Errorf("run length = %q", got)
	}

	// An untilMet goal counts periods, whatever its count and unit
	tenDays := GoalPeriod{PeriodUntilMet, PeriodDay, 10}
	if got := GoalStreakText(&Run{IsStreak: true, Length: 3}, tenDays); got != "3-period goal streak" {
		t.Errorf("streak = %q", got)
	}
	if got := GoalRunLength(Run{Length: 3}, tenDays); got != "3 periods" {
		t.Errorf("run length = %q", got)
	}
	if got := PreviousSpan(tenDays); got != "the last period" {
		t.Errorf("previous = %q", got)
	}

	// Day names on Wednesday 9 Dec 2026
	wed := date(t, "2026-12-09")
	for d, want := range map[string]string{"2026-12-08": "today", "2026-12-09": "today", "2026-12-10": "tomorrow", "2026-12-13": "Sunday", "2026-12-15": "Tuesday", "2026-12-16": "16 Dec", "2027-01-05": "5 Jan 2027", "2027-09-30": "30 Sept 2027"} {
		if got := comingDayName(date(t, d), wed); got != want {
			t.Errorf("comingDayName(%s) = %q, want %q", d, got, want)
		}
	}

	for _, tc := range [][4]string{
		{"2026-12-07", "2026-12-13", "2026-12-09", "Mon 7 to Sun 13 Dec"},
		{"2026-11-30", "2026-12-13", "2026-12-09", "Mon 30 Nov to Sun 13 Dec"},
		{"2026-10-01", "2026-12-31", "2026-12-09", "Thu 1 Oct to Thu 31 Dec"},
		{"2026-12-30", "2027-01-01", "2026-12-09", "Wed 30 Dec 2026 to Fri 1 Jan 2027"},
		{"2027-01-04", "2027-01-06", "2026-12-09", "Mon 4 to Wed 6 Jan 2027"},
		{"2026-09-28", "2026-10-04", "2026-12-09", "Mon 28 Sept to Sun 4 Oct"},
	} {
		if got := PeriodRangeText(date(t, tc[0]), date(t, tc[1]), date(t, tc[2])); got != tc[3] {
			t.Errorf("PeriodRangeText(%s, %s) = %q, want %q", tc[0], tc[1], got, tc[3])
		}
	}
	for _, tc := range []struct {
		p                     GoalPeriod
		from, to, today, want string
	}{
		{week, "2026-12-07", "2026-12-13", "2026-12-09", "This period: Mon 7 to Sun 13 Dec"},
		{tenDays, "2026-12-11", "2026-12-20", "2026-12-16", "This period: from Fri 11 Dec, expected by Sun 20 Dec"},
		{tenDays, "2026-12-28", "2027-01-06", "2026-12-28", "This period: from Mon 28 Dec 2026, expected by Wed 6 Jan 2027"},
		{tenDays, "2026-12-11", "2026-12-20", "2027-01-02", "This period: from Fri 11 Dec, expected by Sun 20 Dec 2026"},
	} {
		if got := ThisPeriodText(tc.p, GoalSpan{date(t, tc.from), date(t, tc.to)}, date(t, tc.today)); got != tc.want {
			t.Errorf("ThisPeriodText = %q, want %q", got, tc.want)
		}
	}
	if got := ShortDate(date(t, "2026-09-07")); got != "7 Sept 2026" {
		t.Errorf("ShortDate = %q", got)
	}

	// A goal this package can't read has no words
	rolling := version(t, `{"comparison":"atLeast","value":3,"period":{"type":"rolling","window":"P7D"},"since":"2026-12-01","until":null}`)
	if GoalSentence(counter, rolling) != "" || GoalLine(counter, rolling, GoalStats{}, wed) != (GoalLineParts{}) || GoalSummary(counter, rolling, GoalStats{}, wed) != "" {
		t.Error("an unreadable goal has words")
	}
}
