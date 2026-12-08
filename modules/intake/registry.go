package intake

import (
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/myblueton-sw/hybrid_billing/packages/primitives/decimal"
)

type artifact struct {
	spec          Spec
	print         string
	declared      map[string]decimal.Decimal
	state         State
	reasons       []string
	abandon       AbandonReason
	retire        RetireReason
	chunks        map[int]string
	rows          map[string]row
	count         int
	held          int
	sums          map[string]*exact
	digest        string
	sequence      uint64
	verified      *Verification
	contradiction int
	unavailable   bool
	link          *LinkState
	registered    time.Time
	changed       time.Time
	original      *artifact
}

type document struct {
	id        string
	subject   Subject
	kind      KeyKind
	highest   uint64
	artifacts []*artifact
	withdrawn map[uint64]bool
}

type manifest struct {
	view       ManifestView
	sums       map[string]string
	records    []ManifestRecord
	superseded time.Time
	gone       bool
}

type subject struct {
	documents []*document
	manifests []*manifest
	evicted   int
	cache     *picture
	epoch     uint64
	profile   string
}

type workspace struct {
	mu        sync.Mutex
	artifacts map[string]*artifact
	documents map[string]*document
	subjects  map[Subject]*subject
	gone      map[string]Tombstone
	records   int
	windows   int
	sequence  uint64
}

type Registry struct {
	mu         sync.Mutex
	built      bool
	replay     bool
	linker     Linker
	limits     Limits
	profile    decimal.Profile
	profiles   map[string]decimal.Profile
	pmu        sync.RWMutex
	clock      func() time.Time
	last       time.Time
	workspaces map[string]*workspace
	artifacts  atomic.Int64
	records    atomic.Int64
	recorder   Recorder
	replaying  bool
	replayAt   time.Time
	replayLink *LinkState
	failed     atomic.Bool
}

func NewRegistry(limits Limits, profile decimal.Profile, clock func() time.Time) (*Registry, error) {
	if !limits.valid() || !profile.Valid() || clock == nil {
		return nil, ErrInvalid
	}
	return &Registry{built: true, limits: limits, profile: profile, clock: clock, workspaces: map[string]*workspace{}}, nil
}

func (r *Registry) now() (time.Time, bool) {
	if r == nil || !r.built || r.failed.Load() {
		return time.Time{}, false
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.replaying {
		if r.replayAt.After(r.last) {
			r.last = r.replayAt
		}
		return r.replayAt, true
	}
	if read := r.clock(); read.After(r.last) {
		r.last = read
	}
	return r.last, true
}

func (r *Registry) space(id string, create bool) *workspace {
	r.mu.Lock()
	defer r.mu.Unlock()
	ws := r.workspaces[id]
	if ws == nil && create {
		ws = &workspace{artifacts: map[string]*artifact{}, documents: map[string]*document{}, subjects: map[Subject]*subject{}, gone: map[string]Tombstone{}}
		r.workspaces[id] = ws
	}
	return ws
}

func (r *Registry) locked(id string) *workspace {
	ws := r.space(id, false)
	if ws != nil {
		ws.mu.Lock()
	}
	return ws
}

func reserve(counter *atomic.Int64, amount, limit int64) bool {
	for {
		held := counter.Load()
		if held+amount > limit {
			return false
		}
		if counter.CompareAndSwap(held, held+amount) {
			return true
		}
	}
}

func (ws *workspace) missing(id string) error {
	if _, gone := ws.gone[id]; gone {
		return ErrEvicted
	}
	return ErrNotFound
}

func (ws *workspace) touch(a *artifact) {
	if sub := ws.subjects[a.spec.Subject]; sub != nil {
		sub.cache = nil
		sub.epoch++
	}
}

func fingerprint(s Spec, declared map[string]decimal.Decimal) string {
	currencies := make([]string, 0, len(declared))
	for currency := range declared {
		currencies = append(currencies, currency)
	}
	sort.Strings(currencies)
	fields := []string{s.ID, s.Subject.WorkspaceID, s.Subject.Provider, s.Subject.Scope, s.Subject.Period, s.Document, string(s.Kind),
		strconv.FormatUint(s.Revision, 10), s.Bytes, string(s.Role), string(s.Holds), s.Original, s.Method,
		strconv.Itoa(s.Chunks), strconv.Itoa(s.Rows), string(s.Totals), strconv.FormatInt(s.Size, 10), strconv.FormatInt(s.Expanded, 10),
		s.Location, s.Collection, string(s.Scan), string(s.Syntax), string(s.Bodies)}
	for _, currency := range currencies {
		fields = append(fields, currency, declared[currency].String())
	}
	fields = append(fields, "\x01", s.Sender, s.Recipient, s.OriginalNumber, s.Uploader.ID, string(s.Uploader.Kind), s.Extractor.ID, string(s.Extractor.Kind))
	stated := make([]string, 0, len(s.StatedTotals))
	for currency := range s.StatedTotals {
		stated = append(stated, currency)
	}
	sort.Strings(stated)
	for _, currency := range stated {
		fields = append(fields, currency, s.StatedTotals[currency])
	}
	if s.Subject.Purpose == PurposeVMHistory {
		fields = append(fields, "\x02", s.Subject.Purpose)
	}
	if s.Profile != "" {
		fields = append(fields, "\x03", s.Profile)
	}
	fields = append(fields, evaluationPrint(s.Evaluation)...)
	fields = append(fields, statedRowsPrint(s.StatedRows)...)
	return strings.Join(fields, "\x00")
}

func (r *Registry) shape(s Spec) (map[string]decimal.Decimal, error) {
	profile, known := r.profileOf(s.Profile)
	if !known {
		return nil, ErrInvalid
	}
	if !s.Subject.valid() || !validID(s.ID) || !validID(s.Document) || !validDigest(s.Bytes) || !validID(s.Location) {
		return nil, ErrInvalid
	}
	if s.Kind != EventKeys && s.Kind != LocatorKeys || s.Subject.Purpose == PurposeDocument && s.Kind != LocatorKeys {
		return nil, ErrInvalid
	}
	if s.Revision < 1 || s.Size <= 0 || s.Expanded < s.Size || s.Chunks < 0 {
		return nil, ErrInvalid
	}
	if s.Collection != "" && !validID(s.Collection) {
		return nil, ErrInvalid
	}
	if !s.Scan.known() || !s.Syntax.known() || !s.Bodies.known() || !validEvaluation(s) {
		return nil, ErrInvalid
	}
	if s.Subject.Purpose == PurposeVMHistory {
		return nil, windowShape(s)
	}
	switch s.Role {
	case Original:
		if s.Holds != Rows && s.Holds != Empty && s.Holds != AwaitingExtraction {
			return nil, ErrInvalid
		}
		if s.Original != "" || s.Method != "" {
			return nil, ErrInvalid
		}
	case Derived:
		if s.Holds != "" || !validID(s.Original) || !validID(s.Method) {
			return nil, ErrInvalid
		}
		if s.Sender != "" || s.Recipient != "" || s.OriginalNumber != "" || len(s.StatedTotals) != 0 {
			return nil, ErrInvalid
		}
	default:
		return nil, ErrInvalid
	}
	if err := r.stated(s); err != nil {
		return nil, err
	}
	if !r.actors(s) {
		return nil, ErrInvalid
	}
	declared := make(map[string]decimal.Decimal, len(s.Sums))
	for currency, text := range s.Sums {
		if !validCurrency(currency) {
			return nil, ErrInvalid
		}
		sum, err := decimal.Parse(profile, text)
		if err != nil {
			return nil, ErrInvalid
		}
		declared[currency] = sum
	}
	if !s.carriesRows() {
		if s.Chunks != 0 || s.Rows != 0 || len(s.Sums) != 0 || s.Totals != "" {
			return nil, ErrInvalid
		}
		return declared, nil
	}
	if s.Totals != SourceStated && s.Totals != CallerComputed || s.Totals == SourceStated && s.Subject.Purpose == PurposeDocument {
		return nil, ErrInvalid
	}
	if s.Role == Original && s.Totals == SourceStated && !statesSums(profile, s.StatedTotals, declared) {
		return nil, ErrInvalid
	}
	if s.Chunks == 0 || len(s.Sums) == 0 || s.Rows < s.Chunks || len(s.Sums) > s.Rows {
		return nil, ErrInvalid
	}
	if s.Chunks > r.limits.Chunks {
		return nil, ErrLimit
	}
	if s.Rows/s.Chunks > r.limits.ChunkRecords || s.Rows/s.Chunks == r.limits.ChunkRecords && s.Rows%s.Chunks != 0 {
		return nil, ErrInvalid
	}
	return declared, nil
}

func windowShape(s Spec) error {
	rowless := s.Role == Original && s.Kind == LocatorKeys && s.Holds == Empty && s.Chunks == 0 && s.Rows == 0 && len(s.Sums) == 0 && s.Totals == ""
	unstated := s.Sender == "" && s.Recipient == "" && s.OriginalNumber == "" && len(s.StatedTotals) == 0 && s.Extractor == Actor{}
	if !rowless || !unstated || s.Collection == "" || s.Uploader.Kind != System || !validID(s.Uploader.ID) {
		return ErrInvalid
	}
	return nil
}

func (r *Registry) stated(s Spec) error {
	if s.StatedRows != 0 {
		if s.StatedRows < 0 {
			return ErrInvalid
		}
		return r.statedRows(s)
	}
	if s.Role != Original {
		return nil
	}
	profile, _ := r.profileOf(s.Profile)
	if !validParty(s.Sender) || !validParty(s.Recipient) || !validParty(s.OriginalNumber) || len(s.StatedTotals) == 0 {
		return ErrInvalid
	}
	for currency, text := range s.StatedTotals {
		if _, err := decimal.Parse(profile, text); err != nil || !validCurrency(currency) {
			return ErrInvalid
		}
	}
	return nil
}

func statesSums(profile decimal.Profile, stated map[string]string, declared map[string]decimal.Decimal) bool {
	if len(stated) != len(declared) {
		return false
	}
	for currency, text := range stated {
		total, err := decimal.Parse(profile, text)
		sum, found := declared[currency]
		if err != nil || !found || !total.Equal(sum) {
			return false
		}
	}
	return true
}

func normalized(profile decimal.Profile, totals map[string]string) map[string]string {
	if totals == nil {
		return nil
	}
	out := make(map[string]string, len(totals))
	for currency, text := range totals {
		if value, err := decimal.Parse(profile, text); err == nil {
			out[currency] = value.String()
		}
	}
	return out
}

func (r *Registry) faults(s Spec) []string {
	var reasons []string
	if s.Size > r.limits.MaxSize {
		reasons = append(reasons, TooLarge)
	}
	if s.Expanded/s.Size > r.limits.MaxRatio || s.Expanded/s.Size == r.limits.MaxRatio && s.Expanded%s.Size != 0 {
		reasons = append(reasons, RatioExceeded)
	}
	for _, check := range []struct {
		result  Check
		failed  string
		missing string
	}{{s.Scan, ScanFailed, ScanNotRun}, {s.Syntax, SyntaxFailed, SyntaxNotRun}, {s.Bodies, BodiesFound, BodiesNotRun}} {
		switch check.result {
		case Failed:
			reasons = append(reasons, check.failed)
		case NotRun:
			if check.missing != ScanNotRun || !r.admitsUnscanned(s) {
				reasons = append(reasons, check.missing)
			}
		}
	}
	return reasons
}

func (r *Registry) Register(s Spec) (State, []string, error) {
	now, ok := r.now()
	if !ok {
		return "", nil, ErrInvalid
	}
	declared, err := r.shape(s)
	if err != nil {
		return "", nil, err
	}
	profile, _ := r.profileOf(s.Profile)
	s.StatedTotals = normalized(profile, s.StatedTotals)
	print := fingerprint(s, declared)
	link, linkErr := r.admitLink(s, now)
	window := s.Subject.Purpose == PurposeVMHistory
	if !window && !reserve(&r.artifacts, 1, int64(r.limits.TotalArtifacts)) {
		return "", nil, ErrLimit
	}
	kept := false
	defer func() {
		if !kept && !window {
			r.artifacts.Add(-1)
		}
	}()
	ws := r.space(s.Subject.WorkspaceID, s.Role != Derived)
	if ws == nil {
		return "", nil, ErrNotFound
	}
	ws.mu.Lock()
	defer ws.mu.Unlock()
	if _, gone := ws.gone[s.ID]; gone {
		return "", nil, ErrEvicted
	}
	if held := ws.artifacts[s.ID]; held != nil {
		if held.print != print {
			return "", nil, ErrConflict
		}
		return held.state, append([]string(nil), held.reasons...), nil
	}
	if linkErr != nil {
		return "", nil, linkErr
	}
	doc := ws.documents[s.Document]
	if doc != nil && (doc.subject != s.Subject || doc.kind != s.Kind) {
		return "", nil, ErrConflict
	}
	if doc != nil && doc.withdrawn[s.Revision] {
		return "", nil, ErrWithdrawn
	}
	if sub := ws.subjects[s.Subject]; sub != nil && sub.profile != s.Profile {
		return "", nil, ErrConflict
	}
	var original *artifact
	if s.Role == Derived {
		original = ws.artifacts[s.Original]
		if original == nil {
			return "", nil, ErrNotFound
		}
		if original.spec.Holds != AwaitingExtraction || original.spec.Document != s.Document || original.spec.Revision != s.Revision {
			return "", nil, ErrRejected
		}
		if original.state != Staging && original.state != Sealed {
			return "", nil, ErrRejected
		}
	}
	if window && ws.windows >= r.limits.VMHistoryArtifacts || !window && len(ws.artifacts)-ws.windows >= r.limits.Artifacts {
		return "", nil, ErrLimit
	}
	if doc == nil {
		doc = &document{id: s.Document, subject: s.Subject, kind: s.Kind}
		ws.documents[s.Document] = doc
		sub := ws.subjects[s.Subject]
		if sub == nil {
			sub = &subject{profile: s.Profile}
			ws.subjects[s.Subject] = sub
		}
		sub.documents = append(sub.documents, doc)
	}
	if s.Revision > doc.highest {
		doc.highest = s.Revision
	}
	stored := s
	stored.Sums = make(map[string]string, len(declared))
	for currency, sum := range declared {
		stored.Sums[currency] = sum.String()
	}
	stored.StatedTotals = normalized(profile, s.StatedTotals)
	made := &artifact{spec: stored, print: print, declared: declared, state: Staging, reasons: r.faults(s),
		chunks: map[int]string{}, rows: map[string]row{}, sums: map[string]*exact{}, registered: now, changed: now, original: original, link: link}
	if len(made.reasons) > 0 {
		made.state = Rejected
		made.rows = nil
	}
	ws.artifacts[s.ID] = made
	if window {
		ws.windows++
	}
	doc.artifacts = append(doc.artifacts, made)
	ws.touch(made)
	kept = true
	if err := r.note(Op{Kind: OpRegister, At: now, Spec: &s, Link: link}); err != nil {
		return "", nil, err
	}
	return made.state, append([]string(nil), made.reasons...), nil
}

func (r *Registry) drop(ws *workspace, a *artifact) {
	ws.records -= a.held
	r.records.Add(-int64(a.held))
	a.held = 0
	a.rows = nil
	ws.touch(a)
}

func (r *Registry) Stage(workspaceID, id string, number int, records []Record) (State, error) {
	now, ok := r.now()
	if !ok || !validID(workspaceID) || !validID(id) || number < 1 || len(records) == 0 || len(records) > r.limits.ChunkRecords {
		return "", ErrInvalid
	}
	keys := make([]string, len(records))
	rows := make([]row, len(records))
	for index, record := range records {
		if !validID(record.Key) || !validDigest(record.Digest) || !validCurrency(record.Currency) || !validID(record.Locator) || record.Entry != "" && record.Entry != EntryTotal && record.Entry != EntryLine {
			return "", ErrInvalid
		}
		amount, err := r.anyAmount(record.Amount)
		if err != nil {
			return "", ErrInvalid
		}
		keys[index] = record.Key
		rows[index] = row{amount: amount, currency: record.Currency, digest: record.Digest, locator: record.Locator, entry: record.Entry}
	}
	if !reserve(&r.records, int64(len(records)), int64(r.limits.TotalRecords)) {
		return "", ErrLimit
	}
	kept := false
	defer func() {
		if !kept {
			r.records.Add(-int64(len(records)))
		}
	}()
	ws := r.locked(workspaceID)
	if ws == nil {
		return "", ErrNotFound
	}
	defer ws.mu.Unlock()
	a := ws.artifacts[id]
	if a == nil {
		return "", ws.missing(id)
	}
	if number > a.spec.Chunks {
		return "", ErrInvalid
	}
	profile, _ := r.profileOf(a.spec.Profile)
	for index, record := range records {
		amount, err := decimal.Parse(profile, record.Amount)
		if err != nil {
			return "", ErrInvalid
		}
		rows[index].amount = amount
	}
	for _, held := range rows {
		if !a.spec.Subject.admits(held.entry) {
			return "", ErrInvalid
		}
	}
	sent := chunkDigest(keys, rows)
	staged, known := a.chunks[number]
	if known && staged == sent {
		return a.state, nil
	}
	if a.state != Staging {
		return "", ErrRejected
	}
	contradicts := known
	seen := make(map[string]bool, len(keys))
	for _, key := range keys {
		if _, held := a.rows[key]; held || seen[key] {
			contradicts = true
		}
		seen[key] = true
	}
	if contradicts {
		a.state = Inconsistent
		a.contradiction = number
		a.changed = now
		r.drop(ws, a)
		if err := r.note(Op{Kind: OpStage, At: now, Workspace: workspaceID, ID: id, Number: number, Records: records}); err != nil {
			return "", err
		}
		return a.state, nil
	}
	if len(records) > r.limits.Records-ws.records {
		return "", ErrLimit
	}
	for index, key := range keys {
		a.rows[key] = rows[index]
		sum := a.sums[rows[index].currency]
		if sum == nil {
			sum = newExact()
			a.sums[rows[index].currency] = sum
		}
		sum.add(rows[index].amount)
	}
	a.chunks[number] = sent
	a.count += len(records)
	a.held += len(records)
	ws.records += len(records)
	a.changed = now
	kept = true
	if err := r.note(Op{Kind: OpStage, At: now, Workspace: workspaceID, ID: id, Number: number, Records: records}); err != nil {
		return "", err
	}
	return a.state, nil
}

func (r *Registry) Staged(workspaceID, id string) (StagedView, error) {
	if _, ok := r.now(); !ok || !validID(workspaceID) || !validID(id) {
		return StagedView{}, ErrInvalid
	}
	ws := r.locked(workspaceID)
	if ws == nil {
		return StagedView{}, ErrNotFound
	}
	defer ws.mu.Unlock()
	a := ws.artifacts[id]
	if a == nil {
		return StagedView{}, ws.missing(id)
	}
	if a.rows == nil {
		return StagedView{}, ErrRejected
	}
	return StagedView{Chunks: len(a.chunks), Rows: a.count, Sums: texts(a.sums), Digest: recordDigest(a.rows), Complete: len(a.chunks) == a.spec.Chunks}, nil
}

func (a *artifact) gaps() []Gap {
	var found []Gap
	if len(a.chunks) != a.spec.Chunks {
		found = append(found, Gap{What: GapChunks})
	}
	if a.count != a.spec.Rows {
		found = append(found, Gap{What: GapRows})
	}
	currencies := map[string]bool{}
	for currency := range a.sums {
		currencies[currency] = true
	}
	for currency := range a.declared {
		currencies[currency] = true
	}
	ordered := make([]string, 0, len(currencies))
	for currency := range currencies {
		ordered = append(ordered, currency)
	}
	sort.Strings(ordered)
	for _, currency := range ordered {
		sum, staged := a.sums[currency]
		stated, declared := a.declared[currency]
		switch {
		case !declared:
			found = append(found, Gap{What: GapCurrency, Currency: currency})
		case !staged:
			found = append(found, Gap{What: GapNoRows, Currency: currency})
		case !sum.equals(stated):
			found = append(found, Gap{What: GapSum, Currency: currency})
		}
	}
	if a.spec.Role == Derived {
		if a.original.state != Sealed {
			found = append(found, Gap{What: GapOriginal})
		}
		if a.verified == nil {
			found = append(found, Gap{What: GapVerified})
		}
	}
	return found
}

func (r *Registry) Seal(workspaceID, id string) (State, []Gap, error) {
	now, ok := r.now()
	if !ok || !validID(workspaceID) || !validID(id) {
		return "", nil, ErrInvalid
	}
	ws := r.locked(workspaceID)
	if ws == nil {
		return "", nil, ErrNotFound
	}
	defer ws.mu.Unlock()
	a := ws.artifacts[id]
	if a == nil {
		return "", nil, ws.missing(id)
	}
	if a.state == Sealed || a.state == Retired {
		return a.state, nil, nil
	}
	if a.state != Staging {
		return "", nil, ErrRejected
	}
	if found := a.gaps(); len(found) > 0 {
		return "", found, ErrRejected
	}
	ws.sequence++
	a.state = Sealed
	a.sequence = ws.sequence
	a.digest = recordDigest(a.rows)
	a.changed = now
	ws.touch(a)
	if err := r.note(Op{Kind: OpSeal, At: now, Workspace: workspaceID, ID: id}); err != nil {
		return "", nil, err
	}
	return a.state, nil, nil
}

func (r *Registry) Abandon(workspaceID, id string, reason AbandonReason) error {
	now, ok := r.now()
	if !ok || !validID(workspaceID) || !validID(id) || !reason.known() {
		return ErrInvalid
	}
	ws := r.locked(workspaceID)
	if ws == nil {
		return ErrNotFound
	}
	defer ws.mu.Unlock()
	a := ws.artifacts[id]
	if a == nil {
		return ws.missing(id)
	}
	if a.state == Abandoned {
		if a.abandon != reason {
			return ErrConflict
		}
		return nil
	}
	if a.state != Staging {
		return ErrRejected
	}
	a.state = Abandoned
	a.abandon = reason
	a.changed = now
	r.drop(ws, a)
	return r.note(Op{Kind: OpAbandon, At: now, Workspace: workspaceID, ID: id, Abandon: reason})
}

func (r *Registry) Retire(workspaceID, id string, reason RetireReason) error {
	now, ok := r.now()
	if !ok || !validID(workspaceID) || !validID(id) || !reason.known() {
		return ErrInvalid
	}
	ws := r.locked(workspaceID)
	if ws == nil {
		return ErrNotFound
	}
	defer ws.mu.Unlock()
	a := ws.artifacts[id]
	if a == nil {
		return ws.missing(id)
	}
	if a.state == Retired {
		if a.retire != reason {
			return ErrConflict
		}
		return nil
	}
	if a.state != Sealed {
		return ErrRejected
	}
	a.state = Retired
	a.retire = reason
	a.changed = now
	r.drop(ws, a)
	return r.note(Op{Kind: OpRetire, At: now, Workspace: workspaceID, ID: id, Retire: reason})
}

func (r *Registry) Artifact(workspaceID, id string) (ArtifactView, error) {
	if _, ok := r.now(); !ok || !validID(workspaceID) || !validID(id) {
		return ArtifactView{}, ErrInvalid
	}
	ws := r.locked(workspaceID)
	if ws == nil {
		return ArtifactView{}, ErrNotFound
	}
	defer ws.mu.Unlock()
	a := ws.artifacts[id]
	if a == nil {
		return ArtifactView{}, ws.missing(id)
	}
	view := ArtifactView{Spec: a.spec, State: a.state, Reasons: append([]string(nil), a.reasons...), AbandonReason: a.abandon, RetireReason: a.retire,
		Rows: a.count, Sums: texts(a.sums), Digest: a.digest, Sequence: a.sequence, Contradiction: a.contradiction, Registered: a.registered, Changed: a.changed}
	view.Spec.Sums = make(map[string]string, len(a.spec.Sums))
	for currency, sum := range a.spec.Sums {
		view.Spec.Sums[currency] = sum
	}
	profile, _ := r.profileOf(a.spec.Profile)
	view.Spec.StatedTotals = normalized(profile, a.spec.StatedTotals)
	if a.verified != nil {
		copied := *a.verified
		view.Verification = &copied
	}
	if a.link != nil {
		copied := *a.link
		view.Link = &copied
	}
	view.Unavailable = a.unavailable
	return view, nil
}

func (r *Registry) References(workspaceID, collection string) bool {
	if _, ok := r.now(); !ok || collection == "" {
		return false
	}
	ws := r.locked(workspaceID)
	if ws == nil {
		return false
	}
	defer ws.mu.Unlock()
	for _, held := range ws.artifacts {
		if held.spec.Collection == collection {
			return true
		}
	}
	return false
}

func (r *Registry) AddProfile(profile decimal.Profile) error {
	if r == nil || !r.built || !profile.Valid() || profile.ID() == r.profile.ID() || !validID(profile.ID()) {
		return ErrInvalid
	}
	r.pmu.Lock()
	defer r.pmu.Unlock()
	if held, known := r.profiles[profile.ID()]; known {
		if held.Revision() != profile.Revision() {
			return ErrConflict
		}
		return nil
	}
	if r.profiles == nil {
		r.profiles = map[string]decimal.Profile{}
	}
	r.profiles[profile.ID()] = profile
	return nil
}

func (r *Registry) profileOf(name string) (decimal.Profile, bool) {
	if name == "" {
		return r.profile, true
	}
	r.pmu.RLock()
	defer r.pmu.RUnlock()
	profile, known := r.profiles[name]
	return profile, known
}

func (r *Registry) anyAmount(text string) (decimal.Decimal, error) {
	amount, err := decimal.Parse(r.profile, text)
	if err == nil {
		return amount, nil
	}
	r.pmu.RLock()
	defer r.pmu.RUnlock()
	for _, profile := range r.profiles {
		if amount, wide := decimal.Parse(profile, text); wide == nil {
			return amount, nil
		}
	}
	return decimal.Decimal{}, err
}
