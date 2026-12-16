package server

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/appendjournal"
	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/exports"
)

const (
	exportsJournalDir     = "exports"
	exportsJournalName    = "exports"
	exportsJournalBytes   = 256 << 20
	exportsLineEnvelope   = 256
	exportsPerWorkspace   = 300
	exportsWorkspaces     = 1
	exportsLines          = 100
	exportsGenerator      = "hb-xlsx-1"
	exportsSchema         = "settlement-1"
	exportsRecordVersion  = 1
	exportsRecordKind     = "export"
	exportsOpGenerate     = "generate"
	exportsOpConfirm      = "confirm"
	exportsZone           = "UTC"
	exportsIDPrefix       = "xp-"
	exportsIDDomain       = "export_v2"
	exportsTimeFormat     = time.RFC3339Nano
	exportsTextBytes      = 512
	exportsStateAwaiting  = "awaiting_confirmation"
	exportsStateConfirmed = "confirmed"
	exportsDocIssued      = "issued"
	exportsDocNotCurrent  = "not_current"
	exportsDocUnavailable = "unavailable"

	reasonIssueNotRecorded    = "issue_not_recorded"
	reasonDocumentNotCurrent  = "document_not_current"
	reasonDocumentUnavailable = "document_unavailable"
	reasonExportConfirmed     = "export_confirmed"
	reasonExportLimit         = "limit"
)

var (
	errExportsFailed = errors.New("the exports journal failed")
	errExportsReplay = errors.New("the exports journal does not replay to its recorded state")
	exportsAtBound   = time.Date(9999, 12, 31, 23, 59, 59, 999999999, time.UTC).Format(exportsTimeFormat)
	exportsReasons   = []string{reasonDocumentNotIssued, reasonDocumentMismatch, reasonIssueNotRecorded, reasonDocumentNotCurrent, reasonDocumentUnavailable, reasonExportConfirmed, reasonExportLimit}
)

type exportFileRecord struct {
	Name   string `json:"name"`
	SHA256 string `json:"sha256"`
	Bytes  int64  `json:"bytes"`
}

type exportLineRecord struct {
	Row      string `json:"row"`
	Source   string `json:"source"`
	Product  string `json:"product"`
	TaxCode  string `json:"tax_code"`
	Quantity string `json:"quantity"`
	Net      string `json:"net"`
	Tax      string `json:"tax"`
}

type exportRequestRecord struct {
	ID         string             `json:"id"`
	Kind       string             `json:"kind"`
	TimeZone   string             `json:"time_zone"`
	Connection string             `json:"connection"`
	Submission string             `json:"submission"`
	Approval   string             `json:"approval"`
	Customer   string             `json:"customer"`
	Period     string             `json:"period"`
	Currency   string             `json:"currency"`
	Scale      int                `json:"scale"`
	Lines      []exportLineRecord `json:"lines"`
}

type exportRecord struct {
	V               int                  `json:"v"`
	Op              string               `json:"op"`
	Workspace       string               `json:"workspace"`
	Actor           string               `json:"actor"`
	At              string               `json:"at"`
	Rationale       string               `json:"rationale"`
	Export          string               `json:"export"`
	Document        string               `json:"document,omitempty"`
	DocumentDigest  string               `json:"document_digest,omitempty"`
	ReviewDigest    string               `json:"review_digest,omitempty"`
	DocumentTotal   string               `json:"document_total,omitempty"`
	Contract        string               `json:"contract,omitempty"`
	Request         *exportRequestRecord `json:"request,omitempty"`
	Generator       string               `json:"generator,omitempty"`
	Schema          string               `json:"schema,omitempty"`
	Profile         string               `json:"profile,omitempty"`
	ProfileRevision string               `json:"profile_revision,omitempty"`
	Data            string               `json:"data"`
	Inputs          string               `json:"inputs,omitempty"`
	Files           []exportFileRecord   `json:"files,omitempty"`
}

type exportMeta struct {
	document, documentDigest, reviewDigest, documentTotal, contract string
	files                                                           []exportFileRecord
}

type exportsHost struct {
	registry *exports.Registry
	journal  *appendjournal.Journal
	max      int64
	at       time.Time
	meta     map[[2]string]*exportMeta
	order    map[string][]string
	failed   bool
	fault    func(string) bool
}

func newExportsHost(journal *appendjournal.Journal, max int64, fault func(string) bool) (*exportsHost, error) {
	profile, err := exportsDecimalProfile()
	if err != nil {
		return nil, err
	}
	h := &exportsHost{journal: journal, max: max, meta: map[[2]string]*exportMeta{}, order: map[string][]string{}, fault: fault}
	registry, err := exports.NewRegistry(exports.Config{Generator: exportsGenerator, Schema: exportsSchema, Numbers: profile},
		exports.Limits{Workspaces: exportsWorkspaces, Artifacts: exportsPerWorkspace, Lines: exportsLines}, func() time.Time { return h.at })
	if err != nil {
		return nil, err
	}
	h.registry = registry
	return h, nil
}

func (s *Server) exportsUsable() bool { return s.exportFiles != nil && !s.exportFiles.failed }

func (h *exportsHost) stamp(now time.Time) time.Time {
	now = now.UTC().Round(0)
	if now.Before(h.at) {
		now = h.at
	}
	h.at = now
	return now
}

func exportIdentity(draft, digest, review string) string {
	sum := sha256.New()
	for _, text := range []string{exportsIDDomain, draft, digest, review} {
		var size [8]byte
		binary.BigEndian.PutUint64(size[:], uint64(len(text)))
		sum.Write(size[:])
		sum.Write([]byte(text))
	}
	return exportsIDPrefix + hex.EncodeToString(sum.Sum(nil))[:40]
}

func encodeExportRecord(rec exportRecord) ([]byte, error) {
	var out bytes.Buffer
	encoder := json.NewEncoder(&out)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(rec); err != nil {
		return nil, err
	}
	return bytes.TrimSuffix(out.Bytes(), []byte("\n")), nil
}

func exportPlaceholderFiles(id string) []exportFileRecord {
	out := []exportFileRecord{}
	for _, suffix := range []string{".xlsx", ".detail.csv", ".machine.csv"} {
		out = append(out, exportFileRecord{Name: id + suffix, SHA256: strings.Repeat("0", 64), Bytes: 1<<63 - 1})
	}
	return out
}

func (h *exportsHost) fits(rec exportRecord, workspace string, adding bool) (bool, error) {
	if adding && len(h.order[workspace]) >= exportsPerWorkspace {
		return false, nil
	}
	data, err := encodeExportRecord(rec)
	if err != nil {
		return false, err
	}
	size := int64(len(data) + exportsLineEnvelope)
	return size <= appendjournal.MaxLine && h.journal.Size()+size <= h.max, nil
}

func (h *exportsHost) append(rec exportRecord) error {
	if h.failed {
		return errExportsFailed
	}
	data, err := encodeExportRecord(rec)
	if err != nil {
		h.failed = true
		return err
	}
	if err := h.journal.AppendPlain(exportsRecordKind, data); err != nil {
		h.failed = true
		return err
	}
	if h.fault != nil && h.fault("exports-append") {
		h.failed = true
		return errExportsFailed
	}
	return nil
}

func exportRequestOf(r exportRequestRecord) exports.Request {
	lines := make([]exports.Line, 0, len(r.Lines))
	for _, l := range r.Lines {
		lines = append(lines, exports.Line{Row: l.Row, Source: l.Source, Product: l.Product, TaxCode: l.TaxCode, Quantity: l.Quantity, Net: l.Net, Tax: l.Tax})
	}
	return exports.Request{ID: r.ID, Kind: r.Kind, TimeZone: r.TimeZone, Spec: exports.Spec{Connection: r.Connection, Submission: r.Submission, Approval: r.Approval,
		Customer: r.Customer, Period: r.Period, Currency: r.Currency, Scale: r.Scale, Lines: lines}}
}

func exportFilesOf(files []exports.File) []exportFileRecord {
	out := make([]exportFileRecord, 0, len(files))
	for _, f := range files {
		out = append(out, exportFileRecord{Name: f.Name, SHA256: f.Digest, Bytes: int64(len(f.Bytes))})
	}
	return out
}

func (h *exportsHost) remember(workspace string, rec exportRecord, art exports.Artifact) {
	h.meta[[2]string{workspace, rec.Export}] = &exportMeta{document: rec.Document, documentDigest: rec.DocumentDigest, reviewDigest: rec.ReviewDigest,
		documentTotal: rec.DocumentTotal, contract: rec.Contract, files: exportFilesOf(art.Files)}
	h.order[workspace] = append(h.order[workspace], rec.Export)
}

func exportsRefusal(err error) error {
	var refusal exports.Refusal
	switch {
	case errors.Is(err, exports.ErrLimit):
		return refuse(commands.PrerequisiteFailed, reasonExportLimit)
	case errors.Is(err, exports.ErrInvalid):
		return refuse(commands.UnsupportedCapability)
	case errors.As(err, &refusal) && refusal.Reason == exports.ReasonSelfApproval:
		return refuse(commands.SelfApprovalDenied)
	case errors.As(err, &refusal) && refusal.Reason == exports.ReasonConfirmed:
		return refuse(commands.PrerequisiteFailed, reasonExportConfirmed)
	case errors.As(err, &refusal), errors.Is(err, exports.ErrNotFound):
		return refuse(commands.PermissionDenied)
	}
	return refuse(commands.DependencyUnavailable)
}
