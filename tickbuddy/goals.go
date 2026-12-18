// SPDX-License-Identifier: GPL-3.0-or-later

package tickbuddy

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

// Goal comparisons, aggregates, period types and units as the server names
// them. A newer server may send others: GoalReadable tells.
const (
	GoalAtLeast = "atLeast"
	GoalAtMost  = "atMost"
	GoalExactly = "exactly"
	GoalBetween = "between"

	GoalSum     = "sum"
	GoalAverage = "average"

	PeriodCalendar = "calendar"
	PeriodFixed    = "fixed"
	PeriodUntilMet = "untilMet"

	PeriodDay   = "day"
	PeriodWeek  = "week"
	PeriodMonth = "month"
)

// Goal states (GoalStats.State). A newer server may send others; the goal
// texts give no state words for them.
const (
	GoalOnTrack     = "onTrack"
	GoalNeededToday = "neededToday"
	GoalMet         = "met"
	GoalCantBeMet   = "cantBeMet"
	GoalAtLimit     = "atLimit"
	GoalOverLimit   = "overLimit"
	GoalNoEntries   = "noEntries"
	GoalInProgress  = "inProgress"
	// Only on a PeriodUntilMet goal: past its period's expected last day and
	// not reached yet, and reached today after it.
	GoalOverdue     = "overdue"
	GoalReachedLate = "reachedLate"
)

// MaxGoalPeriodCount is the most days, weeks or months a goal's period holds.
const MaxGoalPeriodCount = 99

// GoalPeriod is how a goal is measured: Count days (Type PeriodFixed, or
// PeriodCalendar for 1 day), weeks or months (PeriodCalendar). With Type
// PeriodUntilMet each period ends on the day the goal is met and the next
// starts the day after; Count and Unit then say when it is expected to be
// met. Unit and Count may be missing (zero) when Type is one this package
// doesn't know.
type GoalPeriod struct {
	Type  string `json:"type,omitempty"`
	Unit  string `json:"unit,omitempty"`
	Count int    `json:"count,omitempty"`
}

// oneDay reports whether the period is a single day, whatever its type.
func (p GoalPeriod) oneDay() bool { return p.Unit == PeriodDay && p.Count == 1 }

// untilMet reports whether the next period starts when the goal is met.
func (p GoalPeriod) untilMet() bool { return p.Type == PeriodUntilMet }

// sent is the period as a write sends it: on a server with typed periods
// (the goalsUntilMet flag) always with the type, PeriodFixed for 2 or more
// days and PeriodCalendar otherwise unless it is PeriodUntilMet, so a fix
// that leaves PeriodUntilMet doesn't keep it; on an older server without
// those two types, which it picks itself.
func (p GoalPeriod) sent(typed bool) GoalPeriod {
	switch p.Type {
	case "", PeriodCalendar, PeriodFixed:
		p.Type = ""
		if typed {
			p.Type = PeriodCalendar
			if p.Unit == PeriodDay && p.Count > 1 {
				p.Type = PeriodFixed
			}
		}
	}
	return p
}

// kind is the period's type for comparing periods: a 1-day goal is
// PeriodCalendar whether it was saved as that or as PeriodFixed. A 1-day
// PeriodUntilMet goal is a period of its own.
func (p GoalPeriod) kind() string {
	if p.oneDay() && (p.Type == PeriodFixed || p.Type == "") {
		return PeriodCalendar
	}
	return p.Type
}

// readable reports whether this package knows the period: PeriodCalendar
// with weeks, months or 1 day, PeriodFixed with days, or PeriodUntilMet with
// days, weeks or months, 1 to 99 of them.
func (p GoalPeriod) readable() bool {
	if p.Count < 1 || p.Count > MaxGoalPeriodCount {
		return false
	}
	switch p.Type {
	case PeriodCalendar:
		return p.Unit == PeriodWeek || p.Unit == PeriodMonth || p.oneDay()
	case PeriodFixed:
		return p.Unit == PeriodDay
	case PeriodUntilMet:
		return p.Unit == PeriodDay || p.Unit == PeriodWeek || p.Unit == PeriodMonth
	}
	return false
}

// SamePeriod reports whether two periods are the same: type, unit and
// count, a 1-day goal alike whether PeriodCalendar or PeriodFixed, as the
// server compares them for goal streaks.
func SamePeriod(a, b GoalPeriod) bool {
	return a.kind() == b.kind() && a.Unit == b.Unit && a.Count == b.Count
}

// GoalVersion mirrors the server's TickbuddyGoalVersion: one version of a
// goal, applying from Since up to the day before Until (nil while current).
// Value is days on a Yes/No or Choice track, a Counter value or a Number's
// decimal; for GoalBetween the lower end, Value2 the upper. Options are a
// Choice goal's options' places.
//
// It decodes whatever the server sends without failing, keeping the JSON
// as sent: a field of a shape this package doesn't know is left zero and
// makes the version unreadable (Track.GoalReadable). MarshalJSON writes the
// JSON as sent.
type GoalVersion struct {
	ID         int
	GoalID     int
	Comparison string
	Value      Decimal
	Value2     *Decimal
	Aggregate  *string
	Period     GoalPeriod
	Options    []int
	Since      Date
	Until      *Date

	raw json.RawMessage
	bad bool // a field didn't decode
}

// UnmarshalJSON reads a version field by field and never fails.
func (v *GoalVersion) UnmarshalJSON(b []byte) error {
	*v = GoalVersion{raw: compact(b)}
	f, ok := fields(b)
	if !ok {
		v.bad = true
		return nil
	}
	v.bad = !all(
		field(f, "id", &v.ID),
		field(f, "goalId", &v.GoalID),
		field(f, "comparison", &v.Comparison),
		field(f, "value", &v.Value),
		field(f, "value2", &v.Value2),
		field(f, "aggregate", &v.Aggregate),
		field(f, "period", &v.Period),
		field(f, "options", &v.Options),
		field(f, "since", &v.Since),
		field(f, "until", &v.Until),
	)
	return nil
}

// MarshalJSON writes the version as the server sent it, or its fields for
// a version made in Go.
func (v GoalVersion) MarshalJSON() ([]byte, error) {
	if v.raw != nil {
		return v.raw, nil
	}
	return json.Marshal(struct {
		ID         int        `json:"id"`
		GoalID     int        `json:"goalId"`
		Comparison string     `json:"comparison"`
		Value      Decimal    `json:"value"`
		Value2     *Decimal   `json:"value2"`
		Aggregate  *string    `json:"aggregate"`
		Period     GoalPeriod `json:"period"`
		Options    []int      `json:"options"`
		Since      Date       `json:"since"`
		Until      *Date      `json:"until"`
	}{v.ID, v.GoalID, v.Comparison, v.Value, v.Value2, v.Aggregate, v.Period, v.Options, v.Since, v.Until})
}

// Goal mirrors the server's TickbuddyGoal: a track's goal, with every
// version oldest first. MarshalJSON writes it as the server sent it.
type Goal struct {
	ID       int
	TrackID  int
	Versions []GoalVersion

	raw json.RawMessage
}

// UnmarshalJSON reads a goal, failing only when it isn't a JSON object;
// its versions never fail (see GoalVersion).
func (g *Goal) UnmarshalJSON(b []byte) error {
	f, ok := fields(b)
	if !ok {
		return &json.UnmarshalTypeError{Value: "goal", Type: nil}
	}
	*g = Goal{raw: compact(b)}
	field(f, "id", &g.ID)
	field(f, "trackId", &g.TrackID)
	var versions []json.RawMessage
	field(f, "versions", &versions)
	for _, r := range versions {
		var v GoalVersion
		_ = v.UnmarshalJSON(r)
		g.Versions = append(g.Versions, v)
	}
	return nil
}

// MarshalJSON writes the goal as the server sent it.
func (g Goal) MarshalJSON() ([]byte, error) {
	if g.raw != nil {
		return g.raw, nil
	}
	return json.Marshal(struct {
		ID       int           `json:"id"`
		TrackID  int           `json:"trackId"`
		Versions []GoalVersion `json:"versions"`
	}{g.ID, g.TrackID, g.Versions})
}

// Current is the version that applies on today: Until nil and Since not
// after today. A version may start after today, so it is never simply the
// last one.
func (g Goal) Current(today Date) (GoalVersion, bool) {
	for _, v := range g.Versions {
		if v.Until == nil && !today.Before(v.Since) {
			return v, true
		}
	}
	return GoalVersion{}, false
}

// Version is the version with id, if the goal has it.
func (g Goal) Version(id int) (GoalVersion, bool) {
	for _, v := range g.Versions {
		if v.ID == id {
			return v, true
		}
	}
	return GoalVersion{}, false
}

// GoalSpan is a period's first and last day.
type GoalSpan struct {
	From Date `json:"from"`
	To   Date `json:"to"`
}

// GoalVersionStats are one version's own counts of finished periods.
type GoalVersionStats struct {
	ID               int `json:"id"`
	PeriodsMet       int `json:"periodsMet"`
	PeriodsEvaluated int `json:"periodsEvaluated"`
}

// GoalStats mirrors one entry of goals in a stats entry: how a goal stands
// on the stats' end day, worked out by the server. VersionID, Period,
// Progress, State, Remaining, DaysLeft and Current are nil without a
// current version. Current and LongestStreak count periods (multiply by the
// period's Count for days, weeks or months; not on a PeriodUntilMet goal,
// whose periods have no fixed length). On such a goal Period.To is the
// expected last day, in the past while it is overdue. It decodes without failing,
// as GoalVersion does, and MarshalJSON writes it as the server sent it.
type GoalStats struct {
	GoalID           int
	VersionID        *int
	Period           *GoalSpan // the open period
	Progress         *Decimal
	State            *string
	Remaining        *Decimal
	DaysLeft         *int
	NeededAtDayStart bool
	Current          *Run
	LongestStreak    *Run
	PeriodsMet       int
	PeriodsEvaluated int
	Versions         []GoalVersionStats

	raw json.RawMessage
}

// UnmarshalJSON reads the entry field by field and never fails.
func (s *GoalStats) UnmarshalJSON(b []byte) error {
	*s = GoalStats{raw: compact(b)}
	f, ok := fields(b)
	if !ok {
		return nil
	}
	field(f, "goalId", &s.GoalID)
	field(f, "versionId", &s.VersionID)
	field(f, "period", &s.Period)
	field(f, "progress", &s.Progress)
	field(f, "state", &s.State)
	field(f, "remaining", &s.Remaining)
	field(f, "daysLeft", &s.DaysLeft)
	field(f, "neededAtDayStart", &s.NeededAtDayStart)
	field(f, "current", &s.Current)
	field(f, "longestStreak", &s.LongestStreak)
	field(f, "periodsMet", &s.PeriodsMet)
	field(f, "periodsEvaluated", &s.PeriodsEvaluated)
	field(f, "versions", &s.Versions)
	return nil
}

// MarshalJSON writes the entry as the server sent it.
func (s GoalStats) MarshalJSON() ([]byte, error) {
	if s.raw != nil {
		return s.raw, nil
	}
	return json.Marshal(struct {
		GoalID           int                `json:"goalId"`
		VersionID        *int               `json:"versionId"`
		Period           *GoalSpan          `json:"period"`
		Progress         *Decimal           `json:"progress"`
		State            *string            `json:"state"`
		Remaining        *Decimal           `json:"remaining"`
		DaysLeft         *int               `json:"daysLeft"`
		NeededAtDayStart bool               `json:"neededAtDayStart"`
		Current          *Run               `json:"current"`
		LongestStreak    *Run               `json:"longestStreak"`
		PeriodsMet       int                `json:"periodsMet"`
		PeriodsEvaluated int                `json:"periodsEvaluated"`
		Versions         []GoalVersionStats `json:"versions"`
	}{s.GoalID, s.VersionID, s.Period, s.Progress, s.State, s.Remaining, s.DaysLeft, s.NeededAtDayStart, s.Current, s.LongestStreak, s.PeriodsMet, s.PeriodsEvaluated, s.Versions})
}

// StateIs reports whether the entry's state is state.
func (s GoalStats) StateIs(state string) bool { return s.State != nil && *s.State == state }

// NeedsTick reports whether the goal asks for a tick today: GoalNeededToday
// or GoalOverdue.
func (s GoalStats) NeedsTick() bool { return s.StateIs(GoalNeededToday) || s.StateIs(GoalOverdue) }

// VersionCounts are a version's own counts, zero when the entry has none.
func (s GoalStats) VersionCounts(versionID int) GoalVersionStats {
	for _, v := range s.Versions {
		if v.ID == versionID {
			return v
		}
	}
	return GoalVersionStats{ID: versionID}
}

// GoalStats is the stats entry's goal entry for the goal and version, by
// goalId and versionId, never by position: a newer server may send several.
func (s Stats) GoalStats(goalID, versionID int) (GoalStats, bool) {
	for _, g := range s.Goals {
		if g.GoalID == goalID && g.VersionID != nil && *g.VersionID == versionID {
			return g, true
		}
	}
	return GoalStats{}, false
}

// GoalReadable reports whether this package can word v, a goal version on
// t, and so whether a client may show its sentence and states and write to
// it: t is of a type this package knows, and v's period is one it knows
// (PeriodCalendar with weeks, months or 1 day, PeriodFixed with days,
// PeriodUntilMet with any of them, at least or exactly and never an average,
// 1 to 99 of them), its comparison and aggregate are known, and Value2 and
// Options appear only where they belong. Any other goal is shown read-only,
// as its stored values, and never written to.
func (t Track) GoalReadable(v GoalVersion) bool {
	if !t.Known() || v.bad || !v.Period.readable() {
		return false
	}
	switch v.Comparison {
	case GoalAtLeast, GoalAtMost, GoalExactly:
		if v.Value2 != nil {
			return false
		}
	case GoalBetween:
		if v.Value2 == nil {
			return false
		}
	default:
		return false
	}
	if v.Aggregate != nil && (!t.IsNumber() || *v.Aggregate != GoalSum && *v.Aggregate != GoalAverage) {
		return false
	}
	if v.Period.untilMet() && (v.Comparison != GoalAtLeast && v.Comparison != GoalExactly || v.Aggregate != nil && *v.Aggregate != GoalSum) {
		return false
	}
	if len(v.Options) > 0 && !t.IsChoice() {
		return false
	}
	return true
}

// fields reads a JSON object's fields, false when b isn't one.
func fields(b []byte) (map[string]json.RawMessage, bool) {
	var f map[string]json.RawMessage
	if json.Unmarshal(b, &f) != nil || f == nil {
		return nil, false
	}
	return f, true
}

// field decodes the field named name into out, leaving it zero when the
// field is missing (true) or doesn't fit (false).
func field(f map[string]json.RawMessage, name string, out any) bool {
	r, ok := f[name]
	if !ok {
		return true
	}
	if err := json.Unmarshal(r, out); err != nil {
		return false
	}
	return true
}

func all(oks ...bool) bool {
	for _, ok := range oks {
		if !ok {
			return false
		}
	}
	return true
}

func compact(b []byte) json.RawMessage {
	var c bytes.Buffer
	if json.Compact(&c, b) != nil {
		return append(json.RawMessage(nil), b...)
	}
	return c.Bytes()
}

// GoalFields are a goal version's fields as a write sends them.
type GoalFields struct {
	Comparison string
	// Value and Value2 are as typed, trimmed when sent: digits go as a JSON
	// integer, anything else (a Number such as 20.5) as a JSON string, so a
	// Number never passes through a float. Value2 is GoalBetween's upper
	// end; "" leaves it out.
	Value  string
	Value2 string
	// Aggregate is a Number goal's GoalSum or GoalAverage; "" leaves it out.
	Aggregate string
	// Period's Type only matters when it is PeriodUntilMet, which needs the
	// server's goalsUntilMet flag. Any other goes by Unit and Count, and is
	// sent only to a server with that flag.
	Period GoalPeriod
	// Options are a Choice goal's options' places; nil leaves them out.
	Options []int
}

// body is the JSON body of a goal write, the period as GoalPeriod.sent.
func (f GoalFields) body(typed bool) map[string]any {
	b := map[string]any{"comparison": f.Comparison, "value": goalValue(f.Value)}
	if strings.TrimSpace(f.Value2) != "" {
		b["value2"] = goalValue(f.Value2)
	}
	if f.Aggregate != "" {
		b["aggregate"] = f.Aggregate
	}
	b["period"] = f.Period.sent(typed)
	if f.Options != nil {
		b["options"] = f.Options
	}
	return b
}

// goalBody is f as a goal write sends it, after checking the server has the
// flags it needs: goals, and goalsUntilMet for a PeriodUntilMet goal.
func (c *Client) goalBody(ctx context.Context, f GoalFields) (map[string]any, error) {
	if err := c.need(ctx, FeatureGoals); err != nil {
		return nil, err
	}
	typed := c.Has(FeatureGoalsUntilMet)
	if f.Period.untilMet() && !typed {
		return nil, NeedsNewerServer(FeatureGoalsUntilMet)
	}
	return f.body(typed), nil
}

// goalValue is a value as typed, as a write sends it.
func goalValue(s string) any {
	s = strings.TrimSpace(s)
	if n, err := strconv.ParseInt(s, 10, 64); err == nil && allDigits(s) {
		return n
	}
	return s
}

// Goals lists the goals of one track (trackID 0: of every track), each with
// every version, oldest first. The server answers goals of every track
// type, private and archived tracks' included: a client shows only the
// goals of tracks it shows. A goal that isn't a JSON object at all is left
// out rather than failing the others. It needs the server's goals flag; a
// track that doesn't exist is ErrTrackNotFound.
func (c *Client) Goals(ctx context.Context, trackID int) ([]Goal, error) {
	if err := c.need(ctx, FeatureGoals); err != nil {
		return nil, err
	}
	q := url.Values{}
	if trackID != 0 {
		q.Set("trackId", strconv.Itoa(trackID))
	}
	var raw []json.RawMessage
	if err := c.do(ctx, request{method: http.MethodGet, path: "/goals", query: q, retry: true}, &raw); err != nil {
		return nil, err
	}
	var goals []Goal
	for _, r := range raw {
		var g Goal
		if g.UnmarshalJSON(r) == nil {
			goals = append(goals, g)
		}
	}
	return goals, nil
}

// CreateGoal gives a track a goal from since (zero: the server's today) and
// returns it. The server checks the fields and dates and refuses with
// ErrBadRequest and its message: 400 for a field ("At least starts at 1"),
// 409 when the track already has a goal, also an ended one (Error.Reason
// "goalExists": add a version instead). An archived track is ErrReadOnly.
// On a server with the idempotencyKey flag it sends an Idempotency-Key and
// is retried, a repeat answering as the first request did; on an older one
// it is sent once. It needs the server's goals flag, and goalsUntilMet for a
// PeriodUntilMet goal (ErrNeedsNewerServer, nothing sent).
func (c *Client) CreateGoal(ctx context.Context, trackID int, f GoalFields, since Date) (Goal, error) {
	body, err := c.goalBody(ctx, f)
	if err != nil {
		return Goal{}, err
	}
	body["trackId"] = trackID
	if !since.IsZero() {
		body["since"] = since.String()
	}
	var g Goal
	err = c.do(ctx, request{method: http.MethodPost, path: "/goals", body: body, idempotent: true}, &g)
	return g, err
}

// AddGoalVersion changes a goal from since on (zero: the server's today):
// a running current version ends that day. It returns the whole goal. A
// since that clashes with the other versions is ErrBadRequest with the
// server's message (409, Error.Reason "goalDatesOverlap": "A new goal must
// start after 2026-11-30"). Otherwise as CreateGoal.
func (c *Client) AddGoalVersion(ctx context.Context, goalID int, f GoalFields, since Date) (Goal, error) {
	body, err := c.goalBody(ctx, f)
	if err != nil {
		return Goal{}, err
	}
	if !since.IsZero() {
		body["since"] = since.String()
	}
	var g Goal
	err = c.do(ctx, request{method: http.MethodPost, path: goalPath(goalID) + "/versions", body: body, idempotent: true}, &g)
	return g, err
}

// FixGoalVersion changes a version's fields in place, keeping its dates;
// the server evaluates its periods again, so this is for a version with no
// finished period, which loses no result. It returns the whole goal and is
// retried (it sets a state).
func (c *Client) FixGoalVersion(ctx context.Context, goalID, versionID int, f GoalFields) (Goal, error) {
	body, err := c.goalBody(ctx, f)
	if err != nil {
		return Goal{}, err
	}
	var g Goal
	err = c.do(ctx, request{method: http.MethodPut, path: versionPath(goalID, versionID), body: body, retry: true}, &g)
	return g, err
}

// EndGoalVersion ends the current version on until, the first day it no
// longer applies, and returns the whole goal. The server refuses an until
// that isn't after the version's since, and any version but the current
// one (ErrBadRequest, 409). It is retried.
func (c *Client) EndGoalVersion(ctx context.Context, goalID, versionID int, until Date) (Goal, error) {
	if err := c.need(ctx, FeatureGoals); err != nil {
		return Goal{}, err
	}
	body := map[string]string{"until": until.String()}
	var g Goal
	err := c.do(ctx, request{method: http.MethodPut, path: versionPath(goalID, versionID), body: body, retry: true}, &g)
	return g, err
}

// DeleteGoalVersion deletes a version and its results; deleting a goal's
// only version deletes the goal. A version already gone is not an error.
// It works on an archived track too, and is retried.
func (c *Client) DeleteGoalVersion(ctx context.Context, goalID, versionID int) error {
	if err := c.need(ctx, FeatureGoals); err != nil {
		return err
	}
	return c.do(ctx, request{method: http.MethodDelete, path: versionPath(goalID, versionID), retry: true}, nil)
}

func goalPath(goalID int) string { return "/goals/" + strconv.Itoa(goalID) }

func versionPath(goalID, versionID int) string {
	return goalPath(goalID) + "/versions/" + strconv.Itoa(versionID)
}
