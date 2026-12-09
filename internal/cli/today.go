// SPDX-License-Identifier: GPL-3.0-or-later

package cli

import (
	"context"
	"slices"
	"strings"

	"github.com/martinhammer/tickcli/tickbuddy"
)

type dayRow struct {
	Track   string          `json:"track"`
	TrackID int             `json:"trackId"`
	Type    string          `json:"type"`
	Value   tickbuddy.Value `json:"value"`
	Unit    *string         `json:"unit,omitempty"`
	Label   *string         `json:"label,omitempty"`
	Note    *string         `json:"note,omitempty"`
	track   tickbuddy.Track
	// newer is a track of a type this Tickcli doesn't know.
	newer bool
	// goal is the goal line, painted, for pretty output.
	goal string
}

// trackDay is one track's day.
type trackDay struct {
	track int
	date  tickbuddy.Date
}

// journal is the values and notes of a run of days.
type journal struct {
	values map[trackDay]tickbuddy.Value
	notes  map[trackDay]string
}

// readJournal reads the ticks from from to to in one request, and their notes
// when the server has notes.
func readJournal(ctx context.Context, c *tickbuddy.Client, from, to tickbuddy.Date) (journal, error) {
	j := journal{values: map[trackDay]tickbuddy.Value{}, notes: map[trackDay]string{}}
	ticks, err := c.Ticks(ctx, from, to)
	if err != nil {
		return j, err
	}
	for _, t := range ticks {
		j.values[trackDay{t.TrackID, t.Date}] = t.Value
	}
	if c.Has(tickbuddy.FeatureNotes) {
		notes, err := c.Notes(ctx, from, to)
		if err != nil {
			return j, err
		}
		for _, n := range notes {
			j.notes[trackDay{n.TrackID, n.Date}] = n.Text
		}
	}
	return j, nil
}

// value is a track's value on a day, unticked when the journal has no tick.
func (j journal) value(t tickbuddy.Track, day tickbuddy.Date) tickbuddy.Value {
	if v, ok := j.values[trackDay{t.ID, day}]; ok {
		return tickbuddy.ValueFor(t, v)
	}
	return tickbuddy.EmptyValue(t)
}

// row is a track's day, unticked when the journal has no tick.
func (j journal) row(t tickbuddy.Track, day tickbuddy.Date) dayRow {
	k := trackDay{t.ID, day}
	r := dayRow{Track: t.Name, TrackID: t.ID, Type: t.Type, Value: j.value(t, day), track: t, newer: !t.Known()}
	r.Unit, r.Label = valueExtras(t, r.Value)
	if text, ok := j.notes[k]; ok {
		r.Note = &text
	}
	return r
}

func (j journal) rows(tracks []tickbuddy.Track, day tickbuddy.Date) []dayRow {
	var rows []dayRow
	for _, t := range tracks {
		rows = append(rows, j.row(t, day))
	}
	return rows
}

// runToday shows a day's active tracks with their values and notes, and
// archived ones with --archived.
func (a *App) runToday(ctx context.Context) error {
	day, err := a.day()
	if err != nil {
		return err
	}
	c, err := a.connect(ctx)
	if err != nil {
		return err
	}
	tracks, err := c.Tracks(ctx, a.opts.archived)
	if err != nil {
		return err
	}
	listed := a.listed(tracks)
	// Pretty output shows each goal track's goal line, always the real
	// today's: stats are read only when a listed track has a goal, beside
	// the journal.
	var stats *statsRead
	if a.mode() == pretty && slices.ContainsFunc(listed, func(t tickbuddy.Track) bool { return t.Goal != nil }) {
		stats = a.readStats(ctx, c)
	}
	j, err := readJournal(ctx, c, day, day)
	if err != nil {
		return err
	}
	statsByID, err := stats.wait()
	if err != nil {
		return err
	}
	rows := j.rows(listed, day)
	for i := range rows {
		if !rows[i].newer {
			rows[i].goal = a.goalLine(rows[i].track, statsByID[rows[i].TrackID], a.today())
		}
	}
	if a.mode() == jsonMode {
		if rows == nil {
			rows = []dayRow{}
		}
		return a.writeJSON(map[string]any{"date": day, "tracks": rows})
	}
	a.printDay(day, rows)
	return nil
}

// printDay prints a day's rows as the today view does, plain or pretty.
func (a *App) printDay(day tickbuddy.Date, rows []dayRow) {
	if a.mode() == plain {
		for _, r := range rows {
			line := []string{day.String(), flat(r.Track), a.plainValue(r.track, r.Value)}
			if r.Note != nil {
				line = append(line, flat(*r.Note))
			}
			a.printf("%s\n", strings.Join(line, "\t"))
		}
		return
	}

	a.printf("%s\n", a.paint(bold, longDay(day)))
	if len(rows) == 0 {
		a.printf("  No tracks yet.\n")
		return
	}
	w := 1
	for _, r := range rows {
		w = max(w, width(a.symbol(r.track, r.Value)))
	}
	for _, r := range rows {
		sym := a.symbol(r.track, r.Value)
		a.printf("  %s%s  %s%s\n", strings.Repeat(" ", w-width(sym)), a.paintSymbol(sym), flat(r.Track), a.newerLabel(r.newer))
		if r.goal != "" {
			a.printf("%s%s\n", strings.Repeat(" ", w+6), r.goal)
		}
		if r.Note != nil {
			for _, l := range noteLines(*r.Note) {
				a.printf("%s%s\n", strings.Repeat(" ", w+6), a.paint(dim, l))
			}
		}
	}
}

// statsRead is a stats read running beside other reads; nil is none.
type statsRead struct {
	done chan struct{}
	byID map[int]*tickbuddy.Stats
	err  error
}

// readStats starts reading every listed track's stats as of the real today,
// archived ones with --archived.
func (a *App) readStats(ctx context.Context, c *tickbuddy.Client) *statsRead {
	r := &statsRead{done: make(chan struct{})}
	go func() {
		defer close(r.done)
		stats, err := c.Stats(ctx, a.today(), 0, false, a.opts.archived)
		if err != nil {
			r.err = err
			return
		}
		r.byID = map[int]*tickbuddy.Stats{}
		for i := range stats {
			r.byID[stats[i].TrackID] = &stats[i]
		}
	}()
	return r
}

// wait waits for the read and returns the stats by track id; none for nil.
func (r *statsRead) wait() (map[int]*tickbuddy.Stats, error) {
	if r == nil {
		return nil, nil
	}
	<-r.done
	return r.byID, r.err
}
