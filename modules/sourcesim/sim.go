package sourcesim

import (
	"bytes"
	"context"
	"crypto/sha256"
	"embed"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io/fs"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/connectors"
	"github.com/myblueton-sw/hybrid_billing/modules/sourceenvelope"
)

//go:embed fixtures
var embedded embed.FS

const (
	Provider    = "synthetic-cloud"
	Version     = "sourcesim-v1"
	Account     = "synthetic-account-1"
	Parent      = "synthetic-payer"
	Alternative = "approved_file_import"
	Verifier    = connectors.SimulatorVerifier

	ReasonNotSimulated   = "not_simulated"
	ReasonUnknownAccount = "unknown_source_account"
	ReasonUnknownScope   = "unknown_scope"
	ReasonUnknownPeriod  = "unknown_period"
	ReasonWrongKind      = "wrong_source_kind"
	ReasonWrongOperation = "wrong_operation"
	ReasonMemberExport   = "member_export_not_offered"
	ReasonNoInvoice      = "no_invoice"
	ReasonUnknownPart    = "unknown_part"
	ReasonUnknownCursor  = "unknown_cursor"

	quality    = "synthetic"
	costOrigin = "synthetic"
)

var ErrFixture = errors.New("the embedded synthetic fixture is not consistent")

type row struct {
	ID       string `json:"id"`
	Member   string `json:"member"`
	Resource string `json:"resource"`
	Meter    string `json:"meter"`
	Start    string `json:"start"`
	End      string `json:"end"`
	Quantity string `json:"quantity"`
	Unit     string `json:"unit"`
	Amount   string `json:"amount"`
	Currency string `json:"currency"`
	Status   string `json:"status"`
}

type invoiceLine struct {
	ID       string `json:"id"`
	Member   string `json:"member"`
	Amount   string `json:"amount"`
	Currency string `json:"currency"`
}

type listedPart struct {
	ID       string `json:"id"`
	Bytes    int64  `json:"bytes"`
	Rows     int64  `json:"rows"`
	Checksum string `json:"checksum"`
}

type listedPage struct {
	Cursor   string `json:"cursor"`
	Rows     int64  `json:"rows"`
	Checksum string `json:"checksum"`
}

type manifest struct {
	Scope       string       `json:"scope"`
	PeriodStart time.Time    `json:"period_start"`
	PeriodEnd   time.Time    `json:"period_end"`
	Revision    uint64       `json:"revision"`
	Costs       []listedPart `json:"costs"`
	Invoice     *struct {
		Cursor  string       `json:"cursor"`
		Pages   int          `json:"pages"`
		Rows    int64        `json:"rows"`
		Listing []listedPage `json:"listing"`
	} `json:"invoice"`
}

type pageFile struct {
	Cursor string        `json:"cursor"`
	Next   string        `json:"next"`
	Lines  []invoiceLine `json:"lines"`
}

type account struct {
	Account string    `json:"account"`
	Parent  string    `json:"parent"`
	From    time.Time `json:"from"`
	To      time.Time `json:"to"`
	Members []struct {
		Scope string    `json:"scope"`
		From  time.Time `json:"from"`
		To    time.Time `json:"to"`
	} `json:"members"`
}

type costPart struct {
	listed listedPart
	rows   []row
}

type page struct {
	file     pageFile
	rows     int64
	checksum string
}

type month struct {
	scope    string
	start    time.Time
	end      time.Time
	revision uint64
	parts    []costPart
	pages    []page
	cursor   string
}

type fixture struct {
	digest  string
	account account
	months  map[string]*month
}

func monthKey(scope string, start time.Time) string {
	return scope + "|" + start.UTC().Format(time.RFC3339)
}

func validID(id string) bool {
	if id == "" || len(id) > 128 {
		return false
	}
	for index := 0; index < len(id); index++ {
		c := id[index]
		if !(c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '.' || c == '_' || c == ':' || c == '-') {
			return false
		}
	}
	return true
}

func strict(data []byte, into any) error {
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(into); err != nil {
		return ErrFixture
	}
	if decoder.More() {
		return ErrFixture
	}
	return nil
}

func sum(data []byte) string {
	hashed := sha256.Sum256(data)
	return hex.EncodeToString(hashed[:])
}

func files(source fs.FS) (map[string][]byte, string, error) {
	contents := map[string][]byte{}
	err := fs.WalkDir(source, "fixtures", func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		data, err := fs.ReadFile(source, path)
		contents[path] = data
		return err
	})
	if err != nil {
		return nil, "", ErrFixture
	}
	paths := make([]string, 0, len(contents))
	for path := range contents {
		paths = append(paths, path)
	}
	sort.Strings(paths)
	hash := sha256.New()
	for _, path := range paths {
		for _, value := range [][]byte{[]byte(path), contents[path]} {
			var size [8]byte
			binary.BigEndian.PutUint64(size[:], uint64(len(value)))
			hash.Write(size[:])
			hash.Write(value)
		}
	}
	return contents, hex.EncodeToString(hash.Sum(nil)), nil
}

func readRows(data []byte) ([]row, error) {
	rows := []row{}
	for _, text := range strings.Split(strings.TrimSuffix(string(data), "\n"), "\n") {
		var parsed row
		if err := strict([]byte(text), &parsed); err != nil || !validID(parsed.ID) {
			return nil, ErrFixture
		}
		rows = append(rows, parsed)
	}
	return rows, nil
}

func (m *month) load(contents map[string][]byte, dir string, listed manifest) error {
	used := map[string]bool{dir + "/manifest.json": true}
	for _, part := range listed.Costs {
		path := dir + "/" + part.ID + ".jsonl"
		data, known := contents[path]
		if !known || !validID(part.ID) || int64(len(data)) != part.Bytes || sum(data) != part.Checksum {
			return ErrFixture
		}
		rows, err := readRows(data)
		if err != nil || int64(len(rows)) != part.Rows {
			return ErrFixture
		}
		used[path] = true
		m.parts = append(m.parts, costPart{listed: part, rows: rows})
	}
	if listed.Invoice != nil {
		m.cursor = listed.Invoice.Cursor
		cursor, total := listed.Invoice.Cursor, int64(0)
		for index, entry := range listed.Invoice.Listing {
			path := dir + "/invoice-" + strconv.Itoa(index+1) + ".json"
			data, known := contents[path]
			var parsed pageFile
			if !known || entry.Cursor != cursor || sum(data) != entry.Checksum || strict(data, &parsed) != nil || parsed.Cursor != cursor || int64(len(parsed.Lines)) != entry.Rows {
				return ErrFixture
			}
			used[path] = true
			m.pages = append(m.pages, page{file: parsed, rows: entry.Rows, checksum: entry.Checksum})
			cursor, total = parsed.Next, total+entry.Rows
		}
		if cursor != "" || len(m.pages) != listed.Invoice.Pages || total != listed.Invoice.Rows {
			return ErrFixture
		}
	}
	for path := range contents {
		if strings.HasPrefix(path, dir+"/") && !used[path] {
			return ErrFixture
		}
	}
	return nil
}

func load(source fs.FS) (*fixture, error) {
	contents, digest, err := files(source)
	if err != nil {
		return nil, err
	}
	loaded := &fixture{digest: digest, months: map[string]*month{}}
	if err := strict(contents["fixtures/account.json"], &loaded.account); err != nil || loaded.account.Account != Account || loaded.account.Parent != Parent {
		return nil, ErrFixture
	}
	for path, data := range contents {
		if !strings.HasSuffix(path, "/manifest.json") {
			continue
		}
		var listed manifest
		if err := strict(data, &listed); err != nil || listed.Revision == 0 || !listed.PeriodEnd.After(listed.PeriodStart) {
			return nil, ErrFixture
		}
		dir := strings.TrimSuffix(path, "/manifest.json")
		if dir != "fixtures/"+listed.Scope+"/"+listed.PeriodStart.UTC().Format("2006-01") {
			return nil, ErrFixture
		}
		held := &month{scope: listed.Scope, start: listed.PeriodStart.UTC(), end: listed.PeriodEnd.UTC(), revision: listed.Revision}
		if err := held.load(contents, dir, listed); err != nil {
			return nil, err
		}
		loaded.months[monthKey(held.scope, held.start)] = held
	}
	counted := 1
	for _, held := range loaded.months {
		counted += len(held.parts) + len(held.pages) + 1
	}
	if counted != len(contents) {
		return nil, ErrFixture
	}
	return loaded, nil
}

var loaded = sync.OnceValues(func() (*fixture, error) { return load(embedded) })

func Fixture() string {
	held, err := loaded()
	if err != nil {
		return ""
	}
	return held.digest
}

func Condition() connectors.Condition {
	return connectors.Condition{Contract: "direct", Region: "synthetic", Source: Version}
}

func Evidence(checked time.Time, validity time.Duration) connectors.Evidence {
	return connectors.Evidence{Level: connectors.LevelSimulated, Reference: Fixture(), Verifier: Verifier, ProductVersion: Version, CheckedAt: checked, ValidUntil: checked.Add(validity)}
}

func Capabilities(checked time.Time, validity time.Duration) []connectors.Capability {
	made := []connectors.Capability{}
	for _, operation := range []connectors.Operation{connectors.FetchCosts, connectors.FetchInvoices} {
		made = append(made, connectors.Capability{Provider: Provider, Version: Version, Operation: operation, Kind: connectors.ProviderOriginal, Condition: Condition(),
			State: connectors.Simulated, Evidence: Evidence(checked, validity)})
	}
	return made
}

type Simulator struct {
	mu      sync.Mutex
	fixture *fixture
	plan    FaultPlan
	calls   int
	counts  map[string]int
}

var _ connectors.Adapter = (*Simulator)(nil)

func New(plan FaultPlan) (*Simulator, error) {
	if !plan.valid() {
		return nil, connectors.ErrInvalid
	}
	held, err := loaded()
	if err != nil {
		return nil, err
	}
	return &Simulator{fixture: held, plan: plan, counts: map[string]int{}}, nil
}

func refuse(reason string) error {
	return connectors.Refusal{Reason: reason, Answer: connectors.AnswerUnsupported, Alternative: Alternative}
}

func (s *Simulator) member(scope string) (time.Time, time.Time, bool) {
	for _, member := range s.fixture.account.Members {
		if member.Scope == scope {
			return member.From.UTC(), member.To.UTC(), true
		}
	}
	return time.Time{}, time.Time{}, false
}

func (s *Simulator) source(target connectors.Target) error {
	switch {
	case target.Provider != Provider:
		return refuse(ReasonNotSimulated)
	case target.SourceAccount != Account:
		return refuse(ReasonUnknownAccount)
	}
	return nil
}

func (s *Simulator) locate(ctx context.Context, target connectors.Target) (*month, int, error) {
	if err := ctx.Err(); err != nil {
		return nil, 0, err
	}
	if err := s.source(target); err != nil {
		return nil, 0, err
	}
	if target.Kind != connectors.ProviderOriginal {
		return nil, 0, refuse(ReasonWrongKind)
	}
	from, to, isMember := s.member(target.ScopeID)
	switch {
	case target.ScopeID != Parent && !isMember:
		return nil, 0, refuse(ReasonUnknownScope)
	case isMember && !s.plan.MemberExport:
		return nil, 0, refuse(ReasonMemberExport)
	case isMember && (target.PeriodStart.Before(from) || target.PeriodEnd.After(to)):
		return nil, 0, refuse(ReasonUnknownPeriod)
	}
	held := s.fixture.months[monthKey(target.ScopeID, target.PeriodStart)]
	if held == nil || !held.end.Equal(target.PeriodEnd.UTC()) {
		return nil, 0, refuse(ReasonUnknownPeriod)
	}
	count, err := s.call(target)
	if err != nil {
		return nil, count, err
	}
	return held, count, nil
}

func (s *Simulator) Discover(ctx context.Context, target connectors.Target) ([]connectors.Scope, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := s.source(target); err != nil {
		return nil, err
	}
	if _, err := s.call(target); err != nil {
		return nil, err
	}
	scopes := []connectors.Scope{{ID: Parent, From: s.fixture.account.From.UTC(), To: s.fixture.account.To.UTC()}}
	for _, member := range s.fixture.account.Members {
		scopes = append(scopes, connectors.Scope{ID: member.Scope, Parent: Parent, From: member.From.UTC(), To: member.To.UTC()})
	}
	return scopes, nil
}

func (s *Simulator) ValidateConnection(ctx context.Context, target connectors.Target) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, _, err := s.locate(ctx, target)
	return err
}

func (s *Simulator) Checkpoint(ctx context.Context, target connectors.Target) (connectors.Listing, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	held, count, err := s.locate(ctx, target)
	if err != nil {
		return connectors.Listing{}, err
	}
	listing := connectors.Listing{Revision: s.revision(held, count)}
	switch target.Operation {
	case connectors.FetchCosts:
		listing.Shape, listing.Origin = connectors.Files, connectors.SourceListed
		for _, part := range held.parts {
			listing.Parts = append(listing.Parts, connectors.Part{ID: part.listed.ID, Bytes: part.listed.Bytes, Rows: part.listed.Rows, Checksum: part.listed.Checksum})
		}
	case connectors.FetchInvoices:
		if len(held.pages) == 0 {
			return connectors.Listing{}, refuse(ReasonNoInvoice)
		}
		listing.Shape, listing.Cursor, listing.Pages = connectors.Pages, held.cursor, len(held.pages)
		for _, entry := range held.pages {
			listing.Rows += entry.rows
		}
	default:
		return connectors.Listing{}, refuse(ReasonWrongOperation)
	}
	return listing, nil
}

func (s *Simulator) FetchCosts(ctx context.Context, fetch connectors.Fetch) (connectors.Batch, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if fetch.Target.Operation != connectors.FetchCosts {
		return connectors.Batch{}, refuse(ReasonWrongOperation)
	}
	held, count, err := s.locate(ctx, fetch.Target)
	if err != nil {
		return connectors.Batch{}, err
	}
	if err := s.moved(held, count); err != nil {
		return connectors.Batch{}, err
	}
	for _, part := range held.parts {
		if part.listed.ID != fetch.Part {
			continue
		}
		listed := connectors.Part{ID: part.listed.ID, Bytes: part.listed.Bytes, Rows: part.listed.Rows, Checksum: part.listed.Checksum}
		switch fetch.Part {
		case s.plan.MissingPart:
			return connectors.Batch{}, connectors.ErrPartGone
		case s.plan.CorruptPart:
			listed.Checksum = sum([]byte(part.listed.Checksum + ":corrupt"))
			return connectors.Batch{Revision: s.revision(held, count), Part: listed}, nil
		}
		batch := connectors.Batch{Revision: s.revision(held, count), Part: listed}
		for _, given := range part.rows {
			batch.Lines = append(batch.Lines, connectors.Line{Envelope: costEnvelope(fetch.Target, batch.Revision, given), Member: given.Member})
		}
		return batch, nil
	}
	return connectors.Batch{}, refuse(ReasonUnknownPart)
}

func (s *Simulator) FetchInvoices(ctx context.Context, fetch connectors.Fetch) (connectors.Batch, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if fetch.Target.Operation != connectors.FetchInvoices {
		return connectors.Batch{}, refuse(ReasonWrongOperation)
	}
	held, count, err := s.locate(ctx, fetch.Target)
	if err != nil {
		return connectors.Batch{}, err
	}
	if err := s.moved(held, count); err != nil {
		return connectors.Batch{}, err
	}
	for index, entry := range held.pages {
		if entry.file.Cursor != fetch.Cursor {
			continue
		}
		served := entry
		if fetch.Cursor == s.plan.RepeatedPage && index > 0 {
			served = held.pages[index-1]
		}
		batch := connectors.Batch{Revision: s.revision(held, count), Cursor: entry.file.Cursor, Next: entry.file.Next, Rows: served.rows, Checksum: served.checksum}
		if fetch.Cursor == s.plan.LoopPage {
			batch.Next = held.pages[0].file.Cursor
		}
		for _, line := range served.file.Lines {
			batch.Lines = append(batch.Lines, connectors.Line{Envelope: invoiceEnvelope(fetch.Target, held, batch.Revision, line), Member: line.Member})
		}
		return batch, nil
	}
	return connectors.Batch{}, refuse(ReasonUnknownCursor)
}

func base(target connectors.Target, revision uint64, id string) sourceenvelope.Envelope {
	return sourceenvelope.Envelope{Workspace: target.Workspace, Scope: target.ScopeID, Class: sourceenvelope.ClassCost, SourceID: connectors.EnvelopeSource(Provider, Account),
		SourceEventID: id, SchemaVersion: Version, Quality: quality, SourceRevision: strconv.FormatUint(revision, 10), CostOrigin: costOrigin}
}

func costEnvelope(target connectors.Target, revision uint64, given row) sourceenvelope.Envelope {
	made := base(target, revision, given.ID)
	made.MeasurementKind, made.ResourceID, made.MeterID, made.Unit = sourceenvelope.KindInterval, given.Resource, given.Meter, given.Unit
	made.EventTime, made.PeriodStart, made.PeriodEnd, made.Quantity = given.End, given.Start, given.End, given.Quantity
	made.Amount, made.Currency, made.CostStatus = given.Amount, given.Currency, given.Status
	return made
}

func invoiceEnvelope(target connectors.Target, held *month, revision uint64, line invoiceLine) sourceenvelope.Envelope {
	made := base(target, revision, line.ID)
	resource := line.Member
	if resource == "" {
		resource = Parent
	}
	made.MeasurementKind, made.ResourceID, made.MeterID, made.Unit, made.Quantity = sourceenvelope.KindInstant, resource, "invoice", "invoice_line", "1"
	made.EventTime, made.PeriodStart, made.PeriodEnd = held.end.Format(time.RFC3339), held.start.Format(time.RFC3339), held.end.Format(time.RFC3339)
	made.Amount, made.Currency, made.CostStatus = line.Amount, line.Currency, sourceenvelope.CostFinal
	return made
}
