package focusconn

import (
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
)

type record struct {
	watermark    map[string]string
	observation  Check
	conn         Connection
	seq          uint64
	resumedAt    time.Time
	lastDelivery time.Time
	lastChecked  time.Time
	requested    bool
	checks       []Check
	last         map[string]Check
	revisions    map[string][]Revision
}

type space struct {
	records map[string]*record
	order   []string
	next    uint64
}

type Store struct {
	spaces map[string]*space
}

func New() *Store { return &Store{spaces: map[string]*space{}} }

func number(id string) (uint64, bool) {
	text, ok := strings.CutPrefix(id, idPrefix)
	if !ok || text == "" || text[0] == '0' {
		return 0, false
	}
	n, err := strconv.ParseUint(text, 10, 64)
	return n, err == nil
}

func (st *Store) find(workspace, id string) (*record, bool) {
	sp := st.spaces[workspace]
	if sp == nil {
		return nil, false
	}
	r, ok := sp.records[id]
	return r, ok
}

func (st *Store) Has(workspace, id string) bool {
	_, ok := st.find(workspace, id)
	return ok
}

func Domain(cloud, scope, account string) string { return cloud + ":" + scope + ":" + account }

func overlaps(a Connection, cloud, scope, account string) string {
	if a.State != StateActive || a.Cloud != cloud {
		return ""
	}
	if a.Account == account {
		return OverlapSameAccount
	}
	if (a.Scope == ScopeOrganization) != (scope == ScopeOrganization) {
		return OverlapOrganization
	}
	return ""
}

func (st *Store) overlap(workspace, cloud, scope, account string) error {
	sp := st.spaces[workspace]
	if sp == nil {
		return nil
	}
	for _, id := range sp.order {
		if reason := overlaps(sp.records[id].conn, cloud, scope, account); reason != "" {
			return &OverlapError{Reason: reason, With: id}
		}
	}
	return nil
}

func validRequest(r Request) bool {
	return idPattern.MatchString(r.Workspace) && idPattern.MatchString(r.Actor) && idPattern.MatchString(r.Setup) && r.SetupSeq > 0 &&
		localPattern.MatchString(r.Cloud) && r.Label != "" && len(r.Label) <= 320 && idPattern.MatchString(r.Provider) && accountPattern.MatchString(r.Account) &&
		(r.Scope == ScopeAccount || r.Scope == ScopeOrganization) && idPattern.MatchString(r.SourceVersion) && idPattern.MatchString(r.Target) && !r.At.IsZero()
}

func (st *Store) Register(r Request) (Op, error) {
	if !validRequest(r) {
		return Op{}, ErrInvalid
	}
	next, count := uint64(1), 0
	if sp := st.spaces[r.Workspace]; sp != nil {
		next, count = sp.next+1, len(sp.order)
	}
	if count >= MaxConnections {
		return Op{}, ErrLimit
	}
	if err := st.overlap(r.Workspace, r.Cloud, r.Scope, r.Account); err != nil {
		return Op{}, err
	}
	at := r.At.UTC()
	id := idPrefix + strconv.FormatUint(next, 10)
	conn := Connection{Workspace: r.Workspace, ID: id, Setup: r.Setup, SetupSeq: r.SetupSeq, Cloud: r.Cloud, Label: r.Label, Provider: r.Provider,
		Account: r.Account, Scope: r.Scope, SourceVersion: r.SourceVersion, Target: r.Target, Grain: GrainMonth, Domains: []string{Domain(r.Cloud, r.Scope, r.Account)},
		WindowStart: at.Format("2006-01"), Lateness: LatenessSeconds, Replacements: ReplacementLimit, RegisteredBy: r.Actor, RegisteredAt: at, State: StateActive}
	return Op{Kind: KindRegister, At: at, Workspace: r.Workspace, Connection: id, Seq: 1, Actor: r.Actor, Register: &conn}, nil
}

func (st *Store) Resume(workspace, id, actor string, at time.Time) (Op, error) {
	rec, ok := st.find(workspace, id)
	if !ok {
		return Op{}, ErrNotFound
	}
	if !idPattern.MatchString(actor) || at.IsZero() {
		return Op{}, ErrInvalid
	}
	if rec.requested {
		return Op{}, ErrPending
	}
	return Op{Kind: KindResume, At: at.UTC(), Workspace: workspace, Connection: id, Seq: rec.seq + 1, Actor: actor}, nil
}

func validConnection(c Connection, op Op) bool {
	r := Request{Workspace: c.Workspace, Actor: c.RegisteredBy, Setup: c.Setup, SetupSeq: c.SetupSeq, Cloud: c.Cloud, Label: c.Label, Provider: c.Provider,
		Account: c.Account, Scope: c.Scope, SourceVersion: c.SourceVersion, Target: c.Target, At: c.RegisteredAt}
	return validRequest(r) && c.Workspace == op.Workspace && c.ID == op.Connection && c.RegisteredBy == op.Actor && c.RegisteredAt.Equal(op.At) &&
		c.Grain == GrainMonth && slices.Equal(c.Domains, []string{Domain(c.Cloud, c.Scope, c.Account)}) && c.WindowStart == op.At.UTC().Format("2006-01") &&
		c.Lateness > 0 && c.Lateness <= MaxLatenessSeconds && c.Replacements >= 1 && c.Replacements <= MaxReplacementLimit && c.State == StateActive
}

func (st *Store) Apply(op Op) error {
	if op.At.IsZero() || !idPattern.MatchString(op.Workspace) || !idPattern.MatchString(op.Actor) {
		return ErrReplay
	}
	if op.Kind == KindRegister {
		return st.applyRegister(op)
	}
	rec, ok := st.find(op.Workspace, op.Connection)
	if !ok || op.Seq != rec.seq+1 || op.Register != nil {
		return ErrReplay
	}
	switch op.Kind {
	case KindResume:
		if op.Check != nil {
			return ErrReplay
		}
		rec.resumedAt, rec.requested = op.At, true
	case KindCheck:
		if op.Check == nil || !op.Check.At.Equal(op.At) || !rec.admits(*op.Check) {
			return ErrReplay
		}
		rec.note(*op.Check)
	default:
		return ErrReplay
	}
	rec.seq = op.Seq
	return nil
}

func (st *Store) applyRegister(op Op) error {
	sp := st.spaces[op.Workspace]
	next, count := uint64(1), 0
	if sp != nil {
		next, count = sp.next+1, len(sp.order)
	}
	n, ok := number(op.Connection)
	if !ok || n != next || count >= MaxConnections || op.Seq != 1 || op.Check != nil || op.Register == nil || !validConnection(*op.Register, op) {
		return ErrReplay
	}
	c := *op.Register
	if st.overlap(op.Workspace, c.Cloud, c.Scope, c.Account) != nil {
		return ErrReplay
	}
	if sp == nil {
		sp = &space{records: map[string]*record{}}
		st.spaces[op.Workspace] = sp
	}
	c.Domains = slices.Clone(c.Domains)
	sp.next = n
	sp.order = append(sp.order, c.ID)
	sp.records[c.ID] = &record{watermark: map[string]string{}, conn: c, seq: 1, last: map[string]Check{}, revisions: map[string][]Revision{}}
	return nil
}

func validFiles(files []File, registered bool) bool {
	if len(files) > MaxFiles {
		return false
	}
	for _, f := range files {
		if f.Name == "" || len(f.Name) > 200 || !digestPattern.MatchString(f.SHA256) || f.Bytes < 0 || f.Rows < 0 || (f.Artifact != "") != registered ||
			f.Artifact != "" && !idPattern.MatchString(f.Artifact) {
			return false
		}
	}
	return true
}

func (rec *record) admits(c Check) bool {
	if c.Trigger != TriggerPoll && c.Trigger != TriggerCheckNow || !periodPattern.MatchString(c.Period) || c.Reason != "" && (len(c.Reason) > MaxReason || !reasonPattern.MatchString(c.Reason)) {
		return false
	}
	if c.Document != "" && !idPattern.MatchString(c.Document) || c.ExecutionID != "" && !idPattern.MatchString(c.ExecutionID) || c.Manifest != "" && !digestPattern.MatchString(c.Manifest) {
		return false
	}
	if c.Rows < 0 || c.ExpectedRows < 0 || c.Revision < 0 || c.FileCount < len(c.Files) || c.Started.After(c.At) {
		return false
	}
	switch c.State {
	case Complete:
		if c.Document == "" || c.Revision < 1 || c.ExecutionID == "" || c.Manifest == "" {
			return false
		}
	case Partial, Awaiting, Denied, Failed:
		if c.Outcome != "" {
			return false
		}
	default:
		return false
	}
	if c.AssembledSHA256 != "" && (c.FileCount < 2 || !digestPattern.MatchString(c.AssembledSHA256)) {
		return false
	}
	if c.Outcome == Duplicate {
		versions := rec.revisions[c.Document]
		return c.State == Complete && len(versions) > 0 && validParts(c) && validFiles(c.Files, false) && !c.Late && versions[len(versions)-1].SHA256 == c.digest() && olderExport(rec.watermark[c.Document], c.ExecutionID)
	}
	if c.Outcome != Registered {
		known := c.Outcome == "" || c.Outcome == Superseded || c.Outcome == Held || c.Outcome == Refused
		return known && validFiles(c.Files, false) && (c.State == Complete) == (c.Outcome != "") && !c.Late
	}
	if !validParts(c) || c.Rows < 1 || !digestPattern.MatchString(c.digest()) || !validFiles(c.Files, true) {
		return false
	}
	held := rec.revisions[c.Document]
	if len(held) > rec.conn.Replacements || len(held) > 0 && held[len(held)-1].Revision >= c.Revision {
		return false
	}
	return len(held) == 0 || !c.Late
}

func (rec *record) answered(c Check) {
	started := c.Started
	if started.IsZero() {
		started = c.At
	}
	if !rec.resumedAt.After(started) {
		rec.requested = false
	}
}

func (rec *record) note(c Check) {
	rec.answered(c)
	c.Files = slices.Clone(c.Files)
	rec.checks = append(rec.checks, c)
	if len(rec.checks) > MaxChecks {
		rec.checks = slices.Delete(rec.checks, 0, len(rec.checks)-MaxChecks)
	}
	rec.last[c.Period] = c
	rec.lastChecked = c.At
	rec.observation = c
	if c.Outcome == Registered || c.Outcome == Duplicate {
		rec.watermark[c.Document] = c.ExecutionID
	}
	if c.Outcome == Registered {
		f := c.Files[0]
		rec.revisions[c.Document] = append(rec.revisions[c.Document], Revision{Document: c.Document, Period: c.Period, Revision: c.Revision, ExecutionID: c.ExecutionID,
			SHA256: c.digest(), FileCount: c.FileCount, Rows: c.Rows, Artifact: f.Artifact, At: c.At, Late: c.Late})
		rec.lastDelivery = c.At
	}
}

func (c Check) digest() string {
	if len(c.Files) == 1 {
		return c.Files[0].SHA256
	}
	return c.AssembledSHA256
}

func validParts(c Check) bool {
	if len(c.Files) == 0 || len(c.Files) > MaxFiles || len(c.Files) != c.FileCount || c.Rows != c.ExpectedRows {
		return false
	}
	remaining := c.Rows
	for i, f := range c.Files {
		if f.Rows < 0 || f.Rows > remaining || f.Artifact != c.Files[0].Artifact {
			return false
		}
		for _, prev := range c.Files[:i] {
			if prev.Name == f.Name || prev.SHA256 == f.SHA256 {
				return false
			}
		}
		remaining -= f.Rows
	}
	return remaining == 0
}

func olderExport(candidate, last string) bool {
	const format = "20060102T150405Z"
	if len(candidate) < len(format) || len(last) < len(format) {
		return false
	}
	a, err := time.Parse(format, candidate[:len(format)])
	b, e := time.Parse(format, last[:len(format)])
	return err == nil && e == nil && a.Before(b)
}

func periodEnd(period string) time.Time {
	start, _ := time.Parse("2006-01", period)
	return start.AddDate(0, 1, 0)
}

func (st *Store) Plan(workspace, id string, c Check) (Check, bool) {
	rec, ok := st.find(workspace, id)
	if !ok || c.State != Complete {
		return c, false
	}
	held := rec.revisions[c.Document]
	switch {
	case !validParts(c):
		c.Outcome, c.Reason = Held, ReasonMultipleFiles
	case c.Rows < 1:
		c.Outcome, c.Reason = Held, ReasonNoRows
	case slices.ContainsFunc(held, func(r Revision) bool { return r.ExecutionID == c.ExecutionID }):
		c.Outcome = Duplicate
	case len(held) > 0 && held[len(held)-1].Revision >= c.Revision:
		c.Outcome = Superseded
	case len(held) > 0 && olderExport(c.ExecutionID, rec.watermark[c.Document]):
		c.Outcome = Superseded
	case len(held) > 0 && held[len(held)-1].SHA256 == c.digest():
		c.Outcome = Duplicate
	case len(held) > rec.conn.Replacements:
		c.Outcome, c.Reason = Held, ReasonReplacementLimit
	default:
		c.Late = len(held) == 0 && c.At.After(periodEnd(c.Period).Add(time.Duration(rec.conn.Lateness)*time.Second))
		return c, true
	}
	return c, false
}

func same(a, b Check) bool {
	return a.State == b.State && a.Outcome == b.Outcome && a.Reason == b.Reason && a.ExecutionID == b.ExecutionID && a.Revision == b.Revision && a.Manifest == b.Manifest
}

func (st *Store) Record(workspace, id string, c Check) (Op, bool) {
	rec, ok := st.find(workspace, id)
	if !ok {
		return Op{}, false
	}
	rec.lastChecked = c.At
	rec.observation = c
	rec.answered(c)
	if c.Outcome == Duplicate && !olderExport(rec.watermark[c.Document], c.ExecutionID) {
		return Op{}, false
	}
	if prior, seen := rec.last[c.Period]; seen && c.Outcome != Registered && same(prior, c) {
		return Op{}, false
	}
	check := c
	return Op{Kind: KindCheck, At: c.At, Workspace: workspace, Connection: id, Seq: rec.seq + 1, Actor: "connection:" + id, Check: &check}, true
}

func (st *Store) Covers(workspace, account string) bool {
	sp := st.spaces[workspace]
	if sp == nil {
		return false
	}
	for _, id := range sp.order {
		if sp.records[id].conn.Account == account {
			return true
		}
	}
	return false
}

func (st *Store) Workspaces() []string {
	out := make([]string, 0, len(st.spaces))
	for ws := range st.spaces {
		out = append(out, ws)
	}
	sort.Strings(out)
	return out
}

func (st *Store) Registrant(workspace, id string) (string, bool) {
	rec, ok := st.find(workspace, id)
	if !ok {
		return "", false
	}
	return rec.conn.RegisteredBy, true
}
