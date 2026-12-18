// SPDX-License-Identifier: GPL-3.0-or-later

package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"github.com/martinhammer/tickcli/tickbuddy"
)

// goalIcon stands for the web's goal icon in pretty output.
const goalIcon = "◎"

// goalUnreadable is where the sentence goes for a goal Tickcli can't read.
const goalUnreadable = "Goal: Tickcli update required"

// goalStatsOf is the stats entry's goal entry for t's current goal, matched
// by goalId and versionId.
func goalStatsOf(t tickbuddy.Track, st *tickbuddy.Stats) (tickbuddy.GoalStats, bool) {
	if t.Goal == nil || st == nil {
		return tickbuddy.GoalStats{}, false
	}
	return st.GoalStats(t.Goal.GoalID, t.Goal.ID)
}

// goalEntry is the stats entry's goal entry for a goal, by its id alone: a
// goal without a current version has one too.
func goalEntry(st *tickbuddy.Stats, goalID int) (tickbuddy.GoalStats, bool) {
	if st == nil {
		return tickbuddy.GoalStats{}, false
	}
	for _, g := range st.Goals {
		if g.GoalID == goalID {
			return g, true
		}
	}
	return tickbuddy.GoalStats{}, false
}

// goalNeeded reports whether t's current goal needs a tick today, overdue
// ones included.
func goalNeeded(t tickbuddy.Track, st *tickbuddy.Stats) bool {
	gs, ok := goalStatsOf(t, st)
	return ok && gs.NeedsTick()
}

// goalLine is Today's goal line for t's current goal as pretty output shows
// it, painted: "◎ At least 3 times per week · 1 of 3 this week · Needed
// today · 3-week goal streak", dimmed but for "Needed today" or "3 days
// overdue" in bold; the sentence alone without a stats entry; "◎ Goal: Tickcli update required"
// for a goal Tickcli can't read; "" without a current goal.
func (a *App) goalLine(t tickbuddy.Track, st *tickbuddy.Stats, today tickbuddy.Date) string {
	if t.Goal == nil {
		return ""
	}
	v := *t.Goal
	if !t.GoalReadable(v) {
		return a.paint(dim, goalIcon+" "+goalUnreadable)
	}
	gs, ok := goalStatsOf(t, st)
	if !ok {
		return a.paint(dim, goalIcon+" "+flat(tickbuddy.GoalSentence(t, v)))
	}
	return a.goalParts(goalIcon+" ", tickbuddy.GoalLine(t, v, gs, today), true)
}

// goalParts paints a goal line's parts after prefix, joined with " · ",
// "Needed today" or "3 days overdue" in bold and the rest dimmed; the
// sentence only with sentence.
func (a *App) goalParts(prefix string, p tickbuddy.GoalLineParts, sentence bool) string {
	var parts []string
	if sentence {
		parts = append(parts, flat(p.Sentence))
	}
	parts = append(parts, p.Progress, p.State, p.Streak)
	var b strings.Builder
	pending := prefix
	first := true
	for i, s := range parts {
		if s == "" {
			continue
		}
		if !first {
			pending += " · "
		}
		first = false
		if p.Needed && s == p.State && i == len(parts)-2 {
			b.WriteString(a.paint(dim, pending))
			b.WriteString(a.paint(bold, s))
			pending = ""
			continue
		}
		pending += s
	}
	if pending != "" {
		b.WriteString(a.paint(dim, pending))
	}
	return b.String()
}

// goalAmount is a goal amount for plain output: a Number's at its
// track's decimal places without the unit, a count as a whole number.
func goalAmount(t tickbuddy.Track, d *tickbuddy.Decimal) string {
	if d == nil {
		return ""
	}
	if t.IsNumber() {
		return d.Format(t.DecimalPlaces)
	}
	return d.String()
}

// goalPlainRun is a goal streak or break for plain output, in periods:
// "streak 3", "break 1" or "none".
func goalPlainRun(r *tickbuddy.Run) string {
	switch {
	case r == nil:
		return "none"
	case r.IsStreak:
		return fmt.Sprintf("streak %d", r.Length)
	}
	return fmt.Sprintf("break %d", r.Length)
}

// goalPlain is one goal's tab-separated line: track, sentence, state,
// progress, remaining, daysLeft, the open period's first and last day, the
// goal streak, periodsMet, periodsEvaluated; empty fields for null, and the
// sentence and state empty for a goal Tickcli can't read.
func goalPlain(t tickbuddy.Track, gs tickbuddy.GoalStats, ok bool) string {
	v := *t.Goal
	readable := t.GoalReadable(v)
	f := []string{flat(t.Name), "", "", "", "", "", "", "", "", "", ""}
	if readable {
		f[1] = flat(tickbuddy.GoalSentence(t, v))
	}
	if !ok {
		return strings.Join(f, "\t")
	}
	if readable && gs.State != nil {
		f[2] = flat(*gs.State)
	}
	f[3], f[4] = goalAmount(t, gs.Progress), goalAmount(t, gs.Remaining)
	if gs.DaysLeft != nil {
		f[5] = strconv.Itoa(*gs.DaysLeft)
	}
	if gs.Period != nil {
		f[6], f[7] = gs.Period.From.String(), gs.Period.To.String()
	}
	f[8] = goalPlainRun(gs.Current)
	f[9], f[10] = strconv.Itoa(gs.PeriodsMet), strconv.Itoa(gs.PeriodsEvaluated)
	return strings.Join(f, "\t")
}

// goalVersionJSON is a version as the server sent it, each field's bytes
// unchanged so no amount passes through a float. With extras (goals' list),
// a Choice's options also as {value, label} and a Number's unit beside its
// amounts, as days carry them; without (the Goal tab), its sentence when
// Tickcli can read it.
func goalVersionJSON(t tickbuddy.Track, v tickbuddy.GoalVersion, extras bool) map[string]json.RawMessage {
	out := map[string]json.RawMessage{}
	b, _ := json.Marshal(v)
	if json.Unmarshal(b, &out) != nil {
		return out
	}
	set := func(k string, x any) {
		if b, err := json.Marshal(x); err == nil {
			out[k] = b
		}
	}
	if !extras {
		if t.GoalReadable(v) {
			set("sentence", tickbuddy.GoalSentence(t, v))
		}
		return out
	}
	if t.IsChoice() && len(v.Options) > 0 {
		type option struct {
			Value int     `json:"value"`
			Label *string `json:"label,omitempty"`
		}
		var opts []option
		for _, n := range v.Options {
			o := option{Value: n}
			if to, ok := t.Option(n); ok {
				o.Label = &to.Label
			}
			opts = append(opts, o)
		}
		set("options", opts)
	}
	if t.IsNumber() && t.Unit != "" {
		set("unit", t.Unit)
	}
	return out
}

// statsJSON is a goal entry as the server sent it, or null.
func statsJSON(gs tickbuddy.GoalStats, ok bool) any {
	if !ok {
		return nil
	}
	return gs
}

func (a *App) goalsCmd() *cobra.Command {
	var needed, neededAtStart bool
	cmd := &cobra.Command{
		Use:   "goals [track] [--needed | --needed-at-start]",
		Short: "Goals and how they stand today, as on Today and the Goal tab",
		Long: `Every track with a goal and how its goal stands today: the goal, its
progress in the open period, its state ("Needed today", "Met this week", …)
and its goal streak, as Tickbuddy's Today shows them. With a track, its Goal
tab: the current goal, its period, and the earlier goals with their results.

Every number and state comes from Tickbuddy; Tickcli only words them. Goals
are set and changed in Tickbuddy on the web or in Tickdroid.

A goal's next period can start when the goal is met: its period ends on the
day it's met, and it shows as overdue until then.

--needed keeps the goals that still need a tick today, overdue ones included,
so a goal ticked this morning drops out. --needed-at-start keeps the goals
that needed a tick when the day began, as the web's Goal filter's "Needed
today", so a goal ticked this morning stays, reading "Met today". Either way
the exit code is 0.
Both list a goal this Tickcli can't read when Tickbuddy says it's needed,
read-only: its goal and state are left empty.

Piped, one tab-separated line per goal: track, goal, state (the API's name,
such as neededToday), progress, remaining, days left, the period's first and
last day, the goal streak in periods ("streak 3", "break 1" or "none"),
periods met and periods evaluated.`,
		Example: `  tickcli goals
  tickcli goals Exercise
  # a reminder: the tracks that still need a tick for their goal
  tickcli goals --needed | cut -f1`,
		Args: args(0, 1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if needed && neededAtStart {
				return usagef("Use --needed or --needed-at-start, not both")
			}
			if len(args) == 1 && (needed || neededAtStart) {
				return usagef("--needed and --needed-at-start list every goal; leave out the track")
			}
			ctx := cmd.Context()
			c, err := a.connect(ctx)
			if err != nil {
				return err
			}
			if !c.Has(tickbuddy.FeatureGoals) {
				return tickbuddy.NeedsNewerServer(tickbuddy.FeatureGoals)
			}
			if len(args) == 1 {
				return a.goalTab(ctx, c, args[0])
			}
			filter := func(gs tickbuddy.GoalStats, ok bool) bool {
				switch {
				case needed:
					return ok && gs.NeedsTick()
				case neededAtStart:
					return ok && gs.NeededAtDayStart
				}
				return true
			}
			return a.goalList(ctx, c, filter, needed || neededAtStart)
		},
	}
	cmd.Flags().BoolVar(&needed, "needed", false, "only goals that still need a tick today, overdue ones included")
	cmd.Flags().BoolVar(&neededAtStart, "needed-at-start", false, "only goals that needed a tick when the day began, as the web's Goal filter")
	return cmd
}

// goalList lists every listed track with a current goal, in journal order,
// that keep keeps.
func (a *App) goalList(ctx context.Context, c *tickbuddy.Client, keep func(tickbuddy.GoalStats, bool) bool, filtered bool) error {
	today := a.today()
	all, err := c.Tracks(ctx, a.opts.archived)
	if err != nil {
		return err
	}
	var tracks []tickbuddy.Track
	for _, t := range a.listed(all) {
		if t.Goal != nil {
			tracks = append(tracks, t)
		}
	}
	statsByID := map[int]*tickbuddy.Stats{}
	if len(tracks) > 0 {
		stats, err := c.Stats(ctx, today, 0, false, a.opts.archived)
		if err != nil {
			return err
		}
		for i := range stats {
			statsByID[stats[i].TrackID] = &stats[i]
		}
	}
	type row struct {
		track tickbuddy.Track
		gs    tickbuddy.GoalStats
		ok    bool
	}
	var rows []row
	for _, t := range tracks {
		gs, ok := goalStatsOf(t, statsByID[t.ID])
		if keep(gs, ok) {
			rows = append(rows, row{t, gs, ok})
		}
	}

	switch a.mode() {
	case jsonMode:
		type out struct {
			Track    string                     `json:"track"`
			TrackID  int                        `json:"trackId"`
			GoalID   int                        `json:"goalId"`
			Sentence *string                    `json:"sentence,omitempty"`
			Version  map[string]json.RawMessage `json:"version"`
			Stats    any                        `json:"stats"`
		}
		list := []out{}
		for _, r := range rows {
			o := out{Track: r.track.Name, TrackID: r.track.ID, GoalID: r.track.Goal.GoalID, Version: goalVersionJSON(r.track, *r.track.Goal, true), Stats: statsJSON(r.gs, r.ok)}
			if r.track.GoalReadable(*r.track.Goal) {
				s := tickbuddy.GoalSentence(r.track, *r.track.Goal)
				o.Sentence = &s
			}
			list = append(list, o)
		}
		return a.writeJSON(list)
	case plain:
		for _, r := range rows {
			a.printf("%s\n", goalPlain(r.track, r.gs, r.ok))
		}
		return nil
	}
	switch {
	case len(tracks) == 0:
		a.printf("No tracks with goals.\n")
		return nil
	case len(rows) == 0 && filtered:
		a.printf("No goals need a tick today.\n")
		return nil
	}
	w := 0
	for _, r := range rows {
		w = max(w, width(flat(r.track.Name)))
	}
	for _, r := range rows {
		// A track of a type Tickcli doesn't know says so instead.
		line := a.goalLine(r.track, statsByID[r.track.ID], today)
		if !r.track.Known() {
			line = a.paint(dim, "(Tickcli update required)")
		}
		a.printf("%s  %s\n", pad(flat(r.track.Name), w), line)
	}
	return nil
}

// goalTab shows one track's goal as the web's Goal tab: the current goal,
// its open period and standing, and the earlier goals with their results.
func (a *App) goalTab(ctx context.Context, c *tickbuddy.Client, name string) error {
	today := a.today()
	all, err := c.Tracks(ctx, true)
	if err != nil {
		return err
	}
	t, err := tickbuddy.Resolve(all, name, a.interactive())
	if err != nil {
		return err
	}
	goals, err := c.Goals(ctx, t.ID)
	if err != nil {
		return err
	}
	var goal *tickbuddy.Goal
	for i := range goals {
		if goals[i].TrackID == t.ID {
			goal = &goals[i]
			break
		}
	}
	var st *tickbuddy.Stats
	if goal != nil {
		stats, err := c.Stats(ctx, today, t.ID, false, false)
		if err != nil {
			return err
		}
		if len(stats) > 0 {
			st = &stats[0]
		}
	}
	gs, ok := tickbuddy.GoalStats{}, false
	if goal != nil {
		gs, ok = goalEntry(st, goal.ID)
	}

	switch a.mode() {
	case jsonMode:
		out := map[string]any{"track": t.Name, "trackId": t.ID, "goal": nil, "stats": statsJSON(gs, ok)}
		if goal != nil {
			g := map[string]json.RawMessage{}
			b, _ := json.Marshal(goal)
			_ = json.Unmarshal(b, &g)
			versions := []map[string]json.RawMessage{}
			for _, v := range goal.Versions {
				versions = append(versions, goalVersionJSON(t, v, false))
			}
			if b, err := json.Marshal(versions); err == nil {
				g["versions"] = b
			}
			out["goal"] = g
		}
		return a.writeJSON(out)
	case plain:
		if t.Goal != nil {
			cur, cok := goalStatsOf(t, st)
			a.printf("%s\n", goalPlain(t, cur, cok))
		}
		return nil
	}

	a.printf("%s%s\n", a.paint(bold, flat(t.Name)), a.newerLabel(!t.Known()))
	var current *tickbuddy.GoalVersion
	if t.Goal != nil && goal != nil {
		if v, found := goal.Version(t.Goal.ID); found {
			current = &v
		}
	}
	if current == nil && t.Goal != nil {
		current = t.Goal
	}
	switch {
	case current == nil && goal != nil && len(goal.Versions) > 0:
		a.printf("  %s\n", a.paint(dim, "No active goal"))
	case current == nil:
		a.printf("  %s\n", a.paint(dim, "No goal yet"))
	case !t.GoalReadable(*current):
		a.printf("  %s\n", a.paint(dim, goalIcon+" "+goalUnreadable))
		a.printf("    %s\n", a.paint(dim, "Since "+tickbuddy.ShortDate(current.Since)))
	default:
		v := *current
		a.printf("  %s %s\n", goalIcon, flat(tickbuddy.GoalSentence(t, v)))
		line := "Since " + tickbuddy.ShortDate(v.Since)
		cur, cok := goalStatsOf(t, st)
		if cok && cur.Period != nil {
			line += " · " + tickbuddy.ThisPeriodText(v.Period, *cur.Period, today)
		}
		a.printf("    %s\n", a.paint(dim, line))
		if cok {
			if s := a.goalParts("", tickbuddy.GoalLine(t, v, cur, today), false); s != "" {
				a.printf("    %s\n", s)
			}
		}
	}

	if goal == nil {
		return nil
	}
	var earlier []tickbuddy.GoalVersion
	for _, v := range goal.Versions {
		if v.Until != nil && (current == nil || v.ID != current.ID) {
			earlier = append(earlier, v)
		}
	}
	if len(earlier) == 0 {
		return nil
	}
	slices.SortStableFunc(earlier, func(x, y tickbuddy.GoalVersion) int { return x.Since.Compare(y.Since) })
	a.printf("  %s\n", "Earlier goals")
	for _, v := range earlier {
		dates := tickbuddy.ShortDate(v.Since) + " to " + tickbuddy.ShortDate(v.Until.AddDays(-1))
		if !t.GoalReadable(v) {
			a.printf("    %s\n", a.paint(dim, goalUnreadable))
			a.printf("      %s\n", a.paint(dim, dates))
			continue
		}
		a.printf("    %s\n", flat(tickbuddy.GoalSentence(t, v)))
		if ok {
			dates += " · " + tickbuddy.VersionResultText(gs.VersionCounts(v.ID), v.Period)
		}
		a.printf("      %s\n", a.paint(dim, dates))
	}
	return nil
}
