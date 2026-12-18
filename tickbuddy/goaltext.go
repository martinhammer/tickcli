// SPDX-License-Identifier: GPL-3.0-or-later

package tickbuddy

import (
	"strconv"
	"strings"
	"time"
)

// The goal texts: a goal's sentence, how it stands and its goal streak, in
// the words of Tickbuddy's web app. The reference is the web's src/goals.ts
// (and comingDayName in src/dates.ts); the tests check every case of the
// shared fixture tests/fixtures/goal-texts.json from the Tickbuddy
// repository, copied to testdata/goal-texts.json. When the web's wording
// changes, the fixture changes with it: copy it again and follow it here.
//
// English only. Numbers are written with a point and no grouping, as
// everywhere in this package's clients ("10000 per day" where the web
// writes "10,000"): a Number's at the track's decimal places, anything else
// whole. Day names come from Go's time package, never the locale. Progress,
// states and goal streaks are the server's (GoalStats); only the words are
// made here.

var comparisonWords = map[string]string{
	GoalAtLeast: "At least",
	GoalAtMost:  "At most",
	GoalExactly: "Exactly",
	GoalBetween: "Between",
}

// GoalSentence is the goal in one sentence, the same on every screen: "At
// least 3 times per week", "At most 15 per week", "At least 100 km in total
// per month", "Between 70.0 and 72.0 kg on average per week", "0 times
// "Bad" per week". A PeriodUntilMet goal says "within": "Exactly 3 times
// within 10 days"; its Number goals are always totals, so they leave "in
// total" out, as a 1-day average leaves out "on average". A Choice option's label is the track's current one. It
// is "" for a goal t.GoalReadable says no to.
func GoalSentence(t Track, v GoalVersion) string {
	if !t.GoalReadable(v) {
		return ""
	}
	value := goalValueText(t, v.Value)
	var amount string
	switch {
	case v.Comparison == GoalBetween:
		amount = "Between " + value + " and " + goalValueText(t, *v.Value2)
	case v.Value.Milli() == 0 && v.Comparison != GoalAtLeast:
		// "at most 0 times" reads as "0 times"
		amount = value
	default:
		amount = comparisonWords[v.Comparison] + " " + value
	}
	parts := []string{amount}
	switch {
	case t.Type == TypeYesNo || t.IsChoice():
		if v.Comparison != GoalBetween && v.Value.Milli() == 1000 {
			parts = append(parts, "time")
		} else {
			parts = append(parts, "times")
		}
		if t.IsChoice() && len(v.Options) > 0 {
			parts = append(parts, optionsText(t, v.Options))
		}
	case t.IsNumber():
		if t.Unit != "" {
			parts = append(parts, t.Unit)
		}
		switch {
		case v.Aggregate == nil || v.Period.untilMet():
		case *v.Aggregate == GoalSum:
			parts = append(parts, "in total")
		case !v.Period.oneDay():
			parts = append(parts, "on average")
		}
	}
	return strings.Join(append(parts, perPeriod(v.Period)), " ")
}

// optionsText names a Choice goal's options in straight double quotes,
// "OK", "Good" or "Great"; four or more are counted, "one of 6 options".
func optionsText(t Track, places []int) string {
	if len(places) >= 4 {
		return "one of " + strconv.Itoa(len(places)) + " options"
	}
	labels := make([]string, len(places))
	for i, p := range places {
		label := strconv.Itoa(p)
		if o, ok := t.Option(p); ok {
			label = o.Label
		}
		labels[i] = `"` + label + `"`
	}
	if len(labels) <= 1 {
		return strings.Join(labels, "")
	}
	return strings.Join(labels[:len(labels)-1], ", ") + " or " + labels[len(labels)-1]
}

// perPeriod is "per day", "per week", "per 2 weeks", "per 3 months"; "within
// a week", "within 10 days" on a PeriodUntilMet goal.
func perPeriod(p GoalPeriod) string {
	if p.untilMet() {
		if p.Count == 1 {
			return "within a " + p.Unit
		}
		return "within " + strconv.Itoa(p.Count) + " " + p.Unit + "s"
	}
	if p.Count == 1 {
		return "per " + p.Unit
	}
	return "per " + strconv.Itoa(p.Count) + " " + p.Unit + "s"
}

// periodSpan is the open period: "today", "this week", "this month",
// "these 3 days", "these 2 weeks"; "this period" on a PeriodUntilMet goal.
func periodSpan(p GoalPeriod) string {
	if p.untilMet() {
		return "this period"
	}
	if p.Count > 1 {
		return "these " + strconv.Itoa(p.Count) + " " + p.Unit + "s"
	}
	if p.Unit == PeriodDay {
		return "today"
	}
	return "this " + p.Unit
}

// endingSpan is periodSpan with the period's last day when it isn't a
// plain day, week or month: "these 3 days, ending Wednesday". Never on a
// PeriodUntilMet goal, whose state names the expected day or the days
// overdue.
func endingSpan(p GoalPeriod, s GoalStats, today Date) string {
	span := periodSpan(p)
	if p.Count < 2 || p.untilMet() || s.Period == nil {
		return span
	}
	return span + ", ending " + comingDayName(s.Period.To, today)
}

// goalValueText is a goal amount as the texts write it: a Number at the
// track's decimal places, anything else whole.
func goalValueText(t Track, d Decimal) string {
	if t.IsNumber() {
		return d.Format(t.DecimalPlaces)
	}
	return d.Format(0)
}

// amountText is goalValueText with a Number's unit.
func amountText(t Track, d Decimal) string {
	s := goalValueText(t, d)
	if t.IsNumber() && t.Unit != "" {
		return s + " " + t.Unit
	}
	return s
}

// lowerEnd is the goal's lower end, nil for at most.
func lowerEnd(v GoalVersion) *Decimal {
	if v.Comparison == GoalAtMost {
		return nil
	}
	return &v.Value
}

// upperEnd is the goal's upper end, nil for at least.
func upperEnd(v GoalVersion) *Decimal {
	switch v.Comparison {
	case GoalBetween:
		return v.Value2
	case GoalAtLeast:
		return nil
	}
	return &v.Value
}

// saysBy reports whether the state names the period's last day itself ("2
// more by Wednesday"): on track and still below the lower end.
func saysBy(v GoalVersion, s GoalStats) bool {
	lo := lowerEnd(v)
	return s.StateIs(GoalOnTrack) && lo != nil && s.Progress != nil && s.Progress.Milli() < lo.Milli()
}

func sub(a, b Decimal) Decimal { return Decimal{a.milli - b.milli} }

// progressText is what's been done so far: "1 of 3 this week", "13 of at
// most 15 this week", "4 of 10 to 20 these 3 months", "71.4 kg on average
// this week", "1 of 3 this period". Empty once met or reached late, and
// without progress.
func progressText(t Track, v GoalVersion, s GoalStats, span string) string {
	if s.StateIs(GoalMet) || s.StateIs(GoalReachedLate) || s.Progress == nil {
		return ""
	}
	if t.IsNumber() && v.Aggregate != nil && *v.Aggregate == GoalAverage {
		return amountText(t, *s.Progress) + " on average " + span
	}
	var target string
	switch {
	case v.Comparison == GoalBetween && v.Value2 != nil:
		target = goalValueText(t, v.Value) + " to " + amountText(t, *v.Value2)
	case v.Comparison == GoalAtMost:
		target = "at most " + amountText(t, v.Value)
	default:
		target = amountText(t, v.Value)
	}
	return goalValueText(t, *s.Progress) + " of " + target + " " + span
}

// stateText is the state in words: "2 more by Sunday", "6 to 16 more by 28
// Feb", "2 under the limit", "Needed today", "Met this week", "Can't be met
// this week" ("4 km below target" on a Number goal), "On target", "At the
// limit", "1 over the limit" ("0.4 kg over the limit"), "No entries yet this
// week", "On target so far", "1.2 kg under so far". A PeriodUntilMet goal
// has some words of its own (untilMetStateText). "" for a state this package
// doesn't know.
func stateText(t Track, v GoalVersion, s GoalStats, today Date, span string) string {
	if s.State == nil {
		return ""
	}
	if v.Period.untilMet() {
		if text := untilMetStateText(t, v, s, today); text != "" {
			return text
		}
	}
	switch *s.State {
	case GoalOnTrack:
		var remaining, progress Decimal
		if s.Remaining != nil {
			remaining = *s.Remaining
		}
		if !saysBy(v, s) {
			return amountText(t, remaining) + " under the limit"
		}
		if s.Progress != nil {
			progress = *s.Progress
		}
		last := today
		if s.Period != nil {
			last = s.Period.To
		}
		by := "by " + comingDayName(last, today)
		if v.Comparison == GoalBetween && v.Value2 != nil {
			return goalValueText(t, remaining) + " to " + amountText(t, sub(*v.Value2, progress)) + " more " + by
		}
		return amountText(t, remaining) + " more " + by
	case GoalNeededToday:
		return "Needed today"
	case GoalMet:
		return "Met " + span
	case GoalCantBeMet:
		// A Number goal can't be met only once its last day has a value: the
		// final shortfall is known
		if lo := lowerEnd(v); t.IsNumber() && lo != nil && s.Progress != nil {
			return amountText(t, sub(*lo, *s.Progress)) + " below target"
		}
		return "Can't be met " + span
	case GoalAtLimit:
		if v.Comparison == GoalExactly {
			return "On target"
		}
		return "At the limit"
	case GoalOverLimit:
		return overText(t, v, s)
	case GoalNoEntries:
		return "No entries yet " + span
	case GoalInProgress:
		return averageHint(t, v, s.Progress)
	}
	return ""
}

// overText is the progress past the upper end: "1 over the limit", "0.4 kg
// over the limit".
func overText(t Track, v GoalVersion, s GoalStats) string {
	var over Decimal
	if hi := upperEnd(v); s.Progress != nil {
		if hi == nil {
			hi = &Decimal{}
		}
		over = sub(*s.Progress, *hi)
	}
	return amountText(t, over) + " over the limit"
}

// untilMetStateText is a PeriodUntilMet goal's state where its words differ,
// "" where they don't ("2 more by Wednesday", "Needed today"): "Can't be met
// on time" (the period carries on), "3 days overdue", and, on the day the
// period closes, "Met today", "Reached today, on target", "Reached today, 1
// over the limit" or "Reached today, 3 days late" (", 1 over the limit" past
// an exact value).
func untilMetStateText(t Track, v GoalVersion, s GoalStats, today Date) string {
	switch *s.State {
	case GoalMet:
		return "Met today"
	case GoalCantBeMet:
		return "Can't be met on time"
	case GoalOverdue:
		return daysPast(s, today) + " overdue"
	case GoalAtLimit:
		return "Reached today, on target"
	case GoalOverLimit:
		return "Reached today, " + overText(t, v, s)
	case GoalReachedLate:
		late := "Reached today, " + daysPast(s, today) + " late"
		if hi := upperEnd(v); hi != nil && s.Progress != nil && s.Progress.Milli() > hi.Milli() {
			return late + ", " + overText(t, v, s)
		}
		return late
	}
	return ""
}

// daysPast is the time from the open period's expected last day to today,
// always in days: "3 days", "1 day".
func daysPast(s GoalStats, today Date) string {
	n := 0
	if s.Period != nil {
		n = s.Period.To.daysUntil(today)
	}
	if n == 1 {
		return "1 day"
	}
	return strconv.Itoa(n) + " days"
}

// averageHint compares a Number goal in progress (an average, or "at least"
// in total on a track allowing negative values) with the goal, rounded to the
// track's decimal places first: "On target so far", "1.2 kg under so far",
// "0.6 kg over so far".
func averageHint(t Track, v GoalVersion, progress *Decimal) string {
	if progress == nil {
		return ""
	}
	places := 0
	if t.IsNumber() {
		places = t.DecimalPlaces
	}
	shown := Decimal{roundMilli(progress.Milli(), places)}
	if lo := lowerEnd(v); lo != nil && shown.Milli() < lo.Milli() {
		return amountText(t, sub(*lo, shown)) + " under so far"
	}
	if hi := upperEnd(v); hi != nil && shown.Milli() > hi.Milli() {
		return amountText(t, sub(shown, *hi)) + " over so far"
	}
	return "On target so far"
}

// roundMilli rounds thousandths half away from zero to places decimals.
func roundMilli(m int64, places int) int64 {
	places = min(max(places, 0), 3)
	scale := int64(1)
	for range 3 - places {
		scale *= 10
	}
	mag := m
	if mag < 0 {
		mag = -mag
	}
	q := mag / scale
	if mag%scale*2 >= scale {
		q++
	}
	if m < 0 {
		return -q * scale
	}
	return q * scale
}

// GoalLineParts are Today's goal line in parts, so a client can place the
// target and set "Needed today" and "3 days overdue" apart.
type GoalLineParts struct {
	Sentence string
	Progress string
	State    string
	// Needed is set when the goal asks for a tick today
	// (GoalStats.NeedsTick), the only states that stand out.
	Needed bool
	Streak string
}

// Text joins the parts that aren't empty with " · ": "At least 3 times per
// week · 1 of 3 this week · Needed today · 3-week goal streak".
func (p GoalLineParts) Text() string {
	var out []string
	for _, s := range []string{p.Sentence, p.Progress, p.State, p.Streak} {
		if s != "" {
			out = append(out, s)
		}
	}
	return strings.Join(out, " · ")
}

// GoalLine is Today's goal line for v, a goal version on t, standing as s
// on today: the sentence, progress, state and goal streak. A period of 2 or
// more days, weeks or months names its last day once ("0 of 2 these 3
// days, ending tomorrow"), never after a state that says "by …". All parts
// are empty for a goal t.GoalReadable says no to; a state this package
// doesn't know leaves the state out and keeps the rest.
func GoalLine(t Track, v GoalVersion, s GoalStats, today Date) GoalLineParts {
	if !t.GoalReadable(v) {
		return GoalLineParts{}
	}
	plain := periodSpan(v.Period)
	ending := plain
	if !saysBy(v, s) {
		ending = endingSpan(v.Period, s, today)
	}
	progress := progressText(t, v, s, ending)
	stateSpan := plain
	if progress == "" {
		stateSpan = ending
	}
	return GoalLineParts{
		Sentence: GoalSentence(t, v),
		Progress: progress,
		State:    stateText(t, v, s, today, stateSpan),
		Needed:   s.NeedsTick(),
		Streak:   GoalStreakText(s.Current, v.Period),
	}
}

// GoalSummary is the sentence and the state, as the web's widget and
// Journal write them: "At least 5 times per week · Needed today", "At least
// 2 times per 3 days · Met these 3 days, ending Wednesday". The sentence
// alone without a state; "" for a goal t.GoalReadable says no to.
func GoalSummary(t Track, v GoalVersion, s GoalStats, today Date) string {
	if !t.GoalReadable(v) {
		return ""
	}
	out := GoalSentence(t, v)
	if state := stateText(t, v, s, today, endingSpan(v.Period, s, today)); state != "" {
		out += " · " + state
	}
	return out
}

// GoalStreakText is a goal streak or break in the period's unit, its
// length in periods times the period's count: "3-week goal streak",
// "6-week goal streak" (3 periods of 2 weeks), "1-week goal break". The
// periods of a PeriodUntilMet goal have no fixed length, so they are
// counted: "3-period goal streak". "" for nil.
func GoalStreakText(r *Run, p GoalPeriod) string {
	if r == nil {
		return ""
	}
	kind := "break"
	if r.IsStreak {
		kind = "streak"
	}
	n, unit := runUnits(*r, p)
	return strconv.Itoa(n) + "-" + unit + " goal " + kind
}

// runUnits is a goal streak's or break's length and the unit it counts.
func runUnits(r Run, p GoalPeriod) (int, string) {
	if p.untilMet() {
		return r.Length, "period"
	}
	return r.Length * p.Count, p.Unit
}

// GoalRunLength is a goal streak's or break's length in the period's unit
// with its word: "3 weeks", "12 days", "1 month"; "3 periods" on a
// PeriodUntilMet goal.
func GoalRunLength(r Run, p GoalPeriod) string {
	n, unit := runUnits(r, p)
	if n == 1 {
		return "1 " + unit
	}
	return strconv.Itoa(n) + " " + unit + "s"
}

// periodsWord is a goal's periods when there are several: "days", "weeks",
// "months"; "periods" for a count above 1 and on a PeriodUntilMet goal.
func periodsWord(p GoalPeriod) string {
	if p.Count > 1 || p.untilMet() {
		return "periods"
	}
	return p.Unit + "s"
}

// MetLabel is the label of the periods met: "Weeks met", "Days met",
// "Months met"; "Periods met" for a count above 1 and on a PeriodUntilMet
// goal.
func MetLabel(p GoalPeriod) string {
	w := periodsWord(p)
	return strings.ToUpper(w[:1]) + w[1:] + " met"
}

// PreviousSpan is the period before the open one: "yesterday", "last week",
// "last month", "the last 2 weeks"; "the last period" on a PeriodUntilMet
// goal.
func PreviousSpan(p GoalPeriod) string {
	if p.untilMet() {
		return "the last period"
	}
	if p.Count > 1 {
		return "the last " + strconv.Itoa(p.Count) + " " + p.Unit + "s"
	}
	if p.Unit == PeriodDay {
		return "yesterday"
	}
	return "last " + p.Unit
}

// VersionResultText is an earlier version's result: "3 of 4 weeks met",
// "met" or "missed" with one evaluated period, "not evaluated" with none;
// "periods" as in MetLabel.
func VersionResultText(s GoalVersionStats, p GoalPeriod) string {
	switch {
	case s.PeriodsEvaluated == 0:
		return "not evaluated"
	case s.PeriodsEvaluated == 1 && s.PeriodsMet == 1:
		return "met"
	case s.PeriodsEvaluated == 1:
		return "missed"
	}
	return strconv.Itoa(s.PeriodsMet) + " of " + strconv.Itoa(s.PeriodsEvaluated) + " " + periodsWord(p) + " met"
}

// ThisPeriodText is the open period on the Goal tab: "This period: Mon 7 to
// Sun 13 Dec"; on a PeriodUntilMet goal, whose last day is only expected,
// "This period: from Fri 11 Dec, expected by Sun 20 Dec", the year as in
// PeriodRangeText.
func ThisPeriodText(p GoalPeriod, open GoalSpan, today Date) string {
	if !p.untilMet() {
		return "This period: " + PeriodRangeText(open.From, open.To, today)
	}
	day := func(d Date, year bool) string {
		s := d.Weekday().String()[:3] + " " + strconv.Itoa(d.Day()) + " " + month(d)
		if year {
			s += " " + strconv.Itoa(d.Year())
		}
		return s
	}
	crosses := open.From.Year() != open.To.Year()
	return "This period: from " + day(open.From, crosses) + ", expected by " + day(open.To, crosses || open.To.Year() != today.Year())
}

// PeriodRangeText is a period's first and last day, the year only when
// it isn't today's: "Mon 7 to Sun 13 Dec", "Mon 30 Nov to Wed 2 Dec", "Wed
// 30 Dec 2026 to Fri 1 Jan 2027".
func PeriodRangeText(from, to, today Date) string {
	withYear := from.Year() != to.Year() || to.Year() != today.Year()
	start := from.Weekday().String()[:3] + " " + strconv.Itoa(from.Day())
	if from.Month() != to.Month() || from.Year() != to.Year() {
		start += " " + month(from)
	}
	if from.Year() != to.Year() {
		start += " " + strconv.Itoa(from.Year())
	}
	end := to.Weekday().String()[:3] + " " + strconv.Itoa(to.Day()) + " " + month(to)
	if withYear {
		end += " " + strconv.Itoa(to.Year())
	}
	return start + " to " + end
}

// ShortDate is "30 Nov 2026".
func ShortDate(d Date) string {
	return strconv.Itoa(d.Day()) + " " + month(d) + " " + strconv.Itoa(d.Year())
}

// comingDayName names a day from today on: "today" (also for a day before
// it), "tomorrow", the weekday within six days ("Sunday"), else "31 Dec",
// with the year when it isn't today's ("31 Jan 2027").
func comingDayName(d, today Date) string {
	switch {
	case !today.Before(d):
		return "today"
	case d == today.AddDays(1):
		return "tomorrow"
	case !today.AddDays(6).Before(d):
		return d.Weekday().String()
	}
	s := strconv.Itoa(d.Day()) + " " + month(d)
	if d.Year() != today.Year() {
		s += " " + strconv.Itoa(d.Year())
	}
	return s
}

// monthShort are the months as the web's en-GB dates abbreviate them:
// "Sept", not Go's "Sep".
var monthShort = [...]string{"Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sept", "Oct", "Nov", "Dec"}

// MonthShort is the month as Tickbuddy's web app abbreviates it in English:
// "Jan", "Feb", …, "Sept", "Oct". Go's time formatting writes "Sep".
func MonthShort(m time.Month) string { return monthShort[m-1] }

func month(d Date) string { return MonthShort(d.Month()) }
