// SPDX-License-Identifier: GPL-3.0-or-later

package tickbuddytest

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Goal is a stored goal. Versions are in the API's own shape (the maps
// GET /api/goals answers), oldest first, so a test can store any shape a
// later server may send, such as a "rolling" period. The fake evaluates
// nothing: a goal's entry in GET /api/stats comes from Stats[track]["goals"].
type Goal struct {
	ID       int
	TrackID  int
	Versions []map[string]any
}

// idemAnswer is a stored answer to a request with an Idempotency-Key.
type idemAnswer struct {
	fingerprint string
	status      int
	body        []byte
}

var uuidForm = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

// AddGoal stores a goal on a track with the given versions (each the API's
// shape; "id", "goalId" and "until" are filled in when missing) and returns
// the goal's id.
func (s *Server) AddGoal(track int, versions ...map[string]any) int {
	s.Mu.Lock()
	defer s.Mu.Unlock()
	s.goalSeq++
	g := &Goal{ID: s.goalSeq, TrackID: track}
	for _, v := range versions {
		v = maps(v)
		if _, ok := v["id"]; !ok {
			s.versionSeq++
			v["id"] = s.versionSeq
		}
		v["goalId"] = g.ID
		if _, ok := v["until"]; !ok {
			v["until"] = nil
		}
		g.Versions = append(g.Versions, v)
	}
	s.Goals = append(s.Goals, g)
	return g.ID
}

// GoalOf returns a copy of the track's goal, if it has one.
func (s *Server) GoalOf(track int) (Goal, bool) {
	s.Mu.Lock()
	defer s.Mu.Unlock()
	for _, g := range s.Goals {
		if g.TrackID == track {
			c := Goal{ID: g.ID, TrackID: g.TrackID}
			for _, v := range g.Versions {
				c.Versions = append(c.Versions, maps(v))
			}
			return c, true
		}
	}
	return Goal{}, false
}

func maps(v map[string]any) map[string]any {
	c := make(map[string]any, len(v))
	for k, x := range v {
		c[k] = x
	}
	return c
}

// today is the server's today: Today, or the machine's date.
func (s *Server) today() string {
	if s.Today != "" {
		return s.Today
	}
	return time.Now().Format(time.DateOnly)
}

// currentGoal is the track's current goal version, nil without one.
func (s *Server) currentGoal(track int) map[string]any {
	for _, g := range s.Goals {
		if g.TrackID != track {
			continue
		}
		for _, v := range g.Versions {
			since, _ := v["since"].(string)
			if v["until"] == nil && since <= s.today() {
				return v
			}
		}
	}
	return nil
}

// trackOut is a track as the API writes it, with its current goal when the
// server has goals.
func (s *Server) trackOut(t Track, order int) map[string]any {
	out := trackJSON(t, order)
	if s.Features["goals"] {
		var g any
		if v := s.currentGoal(t.ID); v != nil {
			g = v
		}
		out["goal"] = g
	}
	return out
}

func goalJSON(g *Goal) map[string]any {
	vs := []any{}
	for _, v := range g.Versions {
		vs = append(vs, v)
	}
	return map[string]any{"id": g.ID, "trackId": g.TrackID, "versions": vs}
}

// unsafeWrite reports whether a request is a write the server honours
// Idempotency-Key on.
func unsafeWrite(method, path string) bool {
	if method != http.MethodPost {
		return false
	}
	switch path {
	case "/tracks", "/ticks/toggle", "/ticks/set", "/ticks/increment", "/notes/append", "/goals":
		return true
	}
	return strings.HasPrefix(path, "/goals/") && strings.HasSuffix(path, "/versions")
}

// serveAPI answers a Tickbuddy API request, honouring Idempotency-Key as
// the server does: a repeat with the same key and request gets the first
// answer and changes nothing, another request with the key is 422.
func (s *Server) serveAPI(w http.ResponseWriter, r *http.Request, path string, raw []byte) {
	k := strings.ToLower(strings.Trim(r.Header.Get("Idempotency-Key"), `"`))
	keyed := k != "" && s.Features["idempotencyKey"] && unsafeWrite(r.Method, path)
	fingerprint := r.Method + " " + path + "\n" + string(raw)
	if keyed {
		switch a, seen := s.idem[k]; {
		case !uuidForm.MatchString(k):
			ocs(w, http.StatusBadRequest, map[string]string{"message": "Idempotency-Key must be a UUID", "reason": "invalidValue"})
			return
		case s.InProgressNext > 0:
			s.InProgressNext--
			ocs(w, http.StatusConflict, map[string]string{"message": "A request with this Idempotency-Key is still being handled", "reason": "requestInProgress"})
			return
		case seen && a.fingerprint != fingerprint:
			ocs(w, http.StatusUnprocessableEntity, map[string]string{"message": "This Idempotency-Key was used for another request", "reason": "idempotencyKeyReused"})
			return
		case seen:
			s.Replays++
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(a.status)
			_, _ = w.Write(a.body)
			return
		}
	}
	rec := httptest.NewRecorder()
	s.api(rec, r, path, raw)
	if keyed && rec.Code < 500 {
		s.idem[k] = idemAnswer{fingerprint, rec.Code, rec.Body.Bytes()}
	}
	if s.lostAnswer {
		s.lostAnswer = false
		w.WriteHeader(http.StatusBadGateway)
		return
	}
	for h, v := range rec.Header() {
		w.Header()[h] = v
	}
	w.WriteHeader(rec.Code)
	_, _ = w.Write(rec.Body.Bytes())
}

// goalBody is a goal write's JSON body.
type goalBody struct {
	TrackID    int             `json:"trackId"`
	Comparison *string         `json:"comparison"`
	Value      json.RawMessage `json:"value"`
	Value2     json.RawMessage `json:"value2"`
	Aggregate  *string         `json:"aggregate"`
	Period     *struct {
		Type  *string `json:"type"`
		Unit  *string `json:"unit"`
		Count *int    `json:"count"`
	} `json:"period"`
	Options []int   `json:"options"`
	Since   *string `json:"since"`
	Until   *string `json:"until"`
}

func (b goalBody) fieldsSent() bool {
	return b.Comparison != nil || b.Value != nil || b.Value2 != nil || b.Aggregate != nil || b.Period != nil || b.Options != nil
}

func goalNotFound(w http.ResponseWriter) {
	ocs(w, http.StatusNotFound, map[string]string{"message": "Goal not found", "reason": "goalNotFound"})
}

func invalid(w http.ResponseWriter, m string) {
	ocs(w, http.StatusBadRequest, map[string]string{"message": m, "reason": "invalidValue"})
}

func goalConflict(w http.ResponseWriter, reason, m string) {
	ocs(w, http.StatusConflict, map[string]string{"message": m, "reason": reason})
}

// archived answers every goal write but the deletes on an archived or
// read-only track with 423, for every client, and reports whether it did.
func archived(w http.ResponseWriter, t *Track) bool {
	if t.writable() {
		return false
	}
	reason := t.ReadOnly
	if reason == "" {
		reason = "archived"
	}
	ocs(w, http.StatusLocked, map[string]string{"message": fmt.Sprintf("%s is %s, so nothing was changed", t.Name, reason), "reason": reason})
	return true
}

var goalNumber = regexp.MustCompile(`^-?[0-9]+(\.[0-9]+)?$`)

// goalValue reads a goal value: a JSON number, or a string holding one.
func goalValue(raw json.RawMessage) (json.Number, bool) {
	var s string
	if json.Unmarshal(raw, &s) != nil {
		s = string(raw)
	}
	s = strings.TrimSpace(s)
	if !goalNumber.MatchString(s) {
		return "", false
	}
	return json.Number(s), true
}

// goalFields checks a write's fields as the server does, roughly, and
// returns the version's fields. keepType is the version's own period type
// on a fix; untilMet says whether the server has goalsUntilMet, without
// which it refuses that type and a 1-day sum, as Tickbuddy 3.3 does.
func goalFields(w http.ResponseWriter, t *Track, b goalBody, keepType string, untilMet bool) (map[string]any, bool) {
	comparisons := []string{"atLeast", "atMost", "exactly", "between"}
	if b.Comparison == nil || !slices.Contains(comparisons, *b.Comparison) {
		invalid(w, "Comparison must be atLeast, atMost, exactly or between")
		return nil, false
	}
	if b.Period == nil || b.Period.Unit == nil || !slices.Contains([]string{"day", "week", "month"}, *b.Period.Unit) {
		invalid(w, "Period unit must be day, week or month")
		return nil, false
	}
	unit, count := *b.Period.Unit, 1
	if b.Period.Count != nil {
		count = *b.Period.Count
	}
	if count < 1 || count > 99 {
		invalid(w, "Periods can be 1 to 99 days, weeks or months")
		return nil, false
	}
	fits := func(typ string) bool {
		return typ == "calendar" && (unit != "day" || count == 1) || typ == "fixed" && unit == "day" || typ == "untilMet" && untilMet
	}
	typ := "calendar"
	if unit == "day" && count > 1 {
		typ = "fixed"
	}
	if keepType != "" && fits(keepType) {
		typ = keepType
	}
	if b.Period.Type != nil {
		if !fits(*b.Period.Type) {
			invalid(w, fmt.Sprintf("Unknown value %q for period type", *b.Period.Type))
			return nil, false
		}
		typ = *b.Period.Type
	}
	const whenMet = "A goal whose next period starts when it's met "
	if typ == "untilMet" && *b.Comparison != "atLeast" && *b.Comparison != "exactly" {
		invalid(w, whenMet+"takes at least or exactly")
		return nil, false
	}
	isCount := t.Type == "boolean" || t.Type == "choice"
	maxDays := count
	switch unit {
	case "week":
		maxDays = 7 * count
	case "month":
		maxDays = 31 * count
	}
	per := unit
	if count > 1 {
		per = fmt.Sprintf("%d %ss", count, unit)
	}
	read := func(raw json.RawMessage) (json.Number, bool) {
		n, ok := goalValue(raw)
		switch {
		case isCount && (!ok || strings.ContainsAny(string(n), ".-") || len(n) > 3 || mustInt(n) > maxDays):
			invalid(w, fmt.Sprintf("Yes/No and Choice goals take a whole number of days, 0 to %d per %s", maxDays, per))
			return "", false
		case t.Type == "number" && !ok:
			invalid(w, "Number tracks take a number, such as 10.4")
			return "", false
		case t.Type == "counter" && (!ok || strings.ContainsAny(string(n), ".-")):
			invalid(w, "Counter goals take a whole number, 0 or more")
			return "", false
		}
		return n, true
	}
	value, ok := read(b.Value)
	if !ok {
		return nil, false
	}
	if *b.Comparison == "atLeast" && t.Type != "number" && mustInt(value) < 1 {
		invalid(w, "At least starts at 1")
		return nil, false
	}
	if n, _ := value.Float64(); typ == "untilMet" && n <= 0 {
		invalid(w, whenMet+"needs a value above 0")
		return nil, false
	}
	var value2 any
	sent2 := b.Value2 != nil && string(b.Value2) != "null" && string(b.Value2) != `""`
	switch {
	case *b.Comparison == "between" && !sent2:
		invalid(w, "Between needs two values")
		return nil, false
	case *b.Comparison != "between" && sent2:
		invalid(w, "value2 is only for between")
		return nil, false
	case sent2:
		v2, ok := read(b.Value2)
		if !ok {
			return nil, false
		}
		value2 = v2
	}
	var aggregate any
	if t.Type == "number" {
		oneDay := unit == "day" && count == 1
		switch {
		case typ == "untilMet" && b.Aggregate != nil && *b.Aggregate != "sum":
			invalid(w, whenMet+"is always in total")
			return nil, false
		case typ == "untilMet":
			aggregate = "sum"
		case !untilMet && oneDay && b.Aggregate != nil && *b.Aggregate == "sum":
			invalid(w, "A goal per day is always an average")
			return nil, false
		case b.Aggregate == nil && oneDay:
			aggregate = "average"
		case b.Aggregate == nil || *b.Aggregate != "sum" && *b.Aggregate != "average":
			invalid(w, "Aggregate must be sum or average")
			return nil, false
		default:
			aggregate = *b.Aggregate
		}
	} else if b.Aggregate != nil {
		invalid(w, "Aggregate is only for number tracks")
		return nil, false
	}
	var options any
	if t.Type == "choice" {
		if len(b.Options) == 0 {
			invalid(w, "Choice goals need at least one option")
			return nil, false
		}
		o := slices.Clone(b.Options)
		slices.Sort(o)
		options = o
	} else if b.Options != nil {
		invalid(w, "Options are only for choice tracks")
		return nil, false
	}
	return map[string]any{
		"comparison": *b.Comparison, "value": value, "value2": value2, "aggregate": aggregate,
		"period": map[string]any{"type": typ, "unit": unit, "count": count}, "options": options,
	}, true
}

func mustInt(n json.Number) int {
	i, _ := strconv.Atoi(string(n))
	return i
}

// goalAPI serves /goals and below.
func (s *Server) goalAPI(w http.ResponseWriter, r *http.Request, path string, raw []byte, answer func(int, any)) {
	if !s.Features["goals"] {
		invalidQuery(w)
		return
	}
	var b goalBody
	if len(raw) > 0 {
		_ = json.Unmarshal(raw, &b)
	}
	parts := strings.Split(strings.Trim(path, "/"), "/")
	var g *Goal
	if len(parts) > 1 {
		id, _ := strconv.Atoi(parts[1])
		for _, x := range s.Goals {
			if x.ID == id {
				g = x
			}
		}
	}
	versionAt := func() int {
		if g == nil || len(parts) < 4 {
			return -1
		}
		id, _ := strconv.Atoi(parts[3])
		for i, v := range g.Versions {
			if n, _ := v["id"].(int); n == id {
				return i
			}
		}
		return -1
	}
	today := s.today()
	since := func() (string, bool) {
		if b.Since == nil {
			return today, true
		}
		if !validDate(*b.Since) || *b.Since > today {
			invalid(w, "The start date must be a date as YYYY-MM-DD, not after today")
			return "", false
		}
		return *b.Since, true
	}

	switch {
	case len(parts) == 1 && r.Method == http.MethodGet:
		id, _ := strconv.Atoi(r.URL.Query().Get("trackId"))
		if id != 0 && s.track(id) == nil {
			s.trackNotFound(w)
			return
		}
		out := []any{}
		for _, x := range s.Goals {
			if id == 0 || x.TrackID == id {
				out = append(out, goalJSON(x))
			}
		}
		ocs(w, http.StatusOK, out)

	case len(parts) == 1 && r.Method == http.MethodPost:
		t := s.track(b.TrackID)
		if t == nil {
			s.trackNotFound(w)
			return
		}
		f, ok := goalFields(w, t, b, "", s.Features["goalsUntilMet"])
		if !ok {
			return
		}
		from, ok := since()
		if !ok {
			return
		}
		for _, x := range s.Goals {
			if x.TrackID == t.ID {
				goalConflict(w, "goalExists", "This track already has a goal")
				return
			}
		}
		if archived(w, t) {
			return
		}
		s.goalSeq++
		s.versionSeq++
		f["id"], f["goalId"], f["since"], f["until"] = s.versionSeq, s.goalSeq, from, nil
		g := &Goal{ID: s.goalSeq, TrackID: t.ID, Versions: []map[string]any{f}}
		s.Goals = append(s.Goals, g)
		answer(http.StatusCreated, goalJSON(g))

	case len(parts) == 3 && parts[2] == "versions" && r.Method == http.MethodPost:
		if g == nil {
			goalNotFound(w)
			return
		}
		t := s.track(g.TrackID)
		f, ok := goalFields(w, t, b, "", s.Features["goalsUntilMet"])
		if !ok {
			return
		}
		from, ok := since()
		if !ok {
			return
		}
		var cur map[string]any
		last := ""
		for _, v := range g.Versions {
			if v["until"] == nil {
				cur = v
			} else if u, _ := v["until"].(string); u > last {
				last = u
			}
		}
		if cur != nil {
			if start, _ := cur["since"].(string); from <= start {
				goalConflict(w, "goalDatesOverlap", "A new goal must start after "+start)
				return
			}
		} else if from < last {
			goalConflict(w, "goalDatesOverlap", "A new goal can't start before "+last)
			return
		}
		if archived(w, t) {
			return
		}
		if cur != nil {
			cur["until"] = from
		}
		s.versionSeq++
		f["id"], f["goalId"], f["since"], f["until"] = s.versionSeq, g.ID, from, nil
		g.Versions = append(g.Versions, f)
		answer(http.StatusCreated, goalJSON(g))

	case len(parts) == 4 && parts[2] == "versions" && r.Method == http.MethodPut:
		i := versionAt()
		if i < 0 {
			goalNotFound(w)
			return
		}
		t, v := s.track(g.TrackID), g.Versions[i]
		if b.Until != nil && b.fieldsSent() {
			invalid(w, "Send goal fields or until, not both")
			return
		}
		if b.Until != nil {
			from, _ := v["since"].(string)
			switch {
			case !validDate(*b.Until):
				invalid(w, "Until must be a date as YYYY-MM-DD")
			case v["until"] != nil:
				goalConflict(w, "goalDatesOverlap", "Only the current goal can be ended")
			case *b.Until <= from:
				goalConflict(w, "goalDatesOverlap", "A goal must end after it starts")
			case !archived(w, t):
				v["until"] = *b.Until
				answer(http.StatusOK, goalJSON(g))
			}
			return
		}
		keep, _ := v["period"].(map[string]any)
		keepType, _ := keep["type"].(string)
		f, ok := goalFields(w, t, b, keepType, s.Features["goalsUntilMet"])
		if !ok || archived(w, t) {
			return
		}
		for k, x := range f {
			v[k] = x
		}
		answer(http.StatusOK, goalJSON(g))

	case len(parts) == 4 && parts[2] == "versions" && r.Method == http.MethodDelete:
		if i := versionAt(); i >= 0 {
			g.Versions = slices.Delete(g.Versions, i, i+1)
			if len(g.Versions) == 0 {
				s.Goals = slices.DeleteFunc(s.Goals, func(x *Goal) bool { return x == g })
			}
		}
		answer(http.StatusNoContent, nil)

	case len(parts) == 2 && r.Method == http.MethodDelete:
		if g != nil {
			s.Goals = slices.DeleteFunc(s.Goals, func(x *Goal) bool { return x == g })
		}
		answer(http.StatusNoContent, nil)

	default:
		invalidQuery(w)
	}
}
