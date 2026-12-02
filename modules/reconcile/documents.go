package reconcile

import (
	"errors"
	"fmt"
	"strconv"

	"github.com/myblueton-sw/hybrid_billing/packages/primitives/decimal"
)

var (
	ErrTotalNotEligible  = fmt.Errorf("%w: total_not_eligible", ErrRejected)
	ErrNotVerified       = fmt.Errorf("%w: extraction_not_verified", ErrRejected)
	ErrMetadataDiffers   = fmt.Errorf("%w: document_metadata_differs", ErrRejected)
	ErrOnPremises        = fmt.Errorf("%w: on_premises_document", ErrRejected)
	ErrRevisionNewer     = fmt.Errorf("%w: input_superseded", ErrRejected)
	ErrInputsUnavailable = fmt.Errorf("%w: inputs_unavailable", ErrRejected)
	ErrMixedPurpose      = fmt.Errorf("%w: mixed_purpose_manifest", ErrRejected)
	ErrNoDocuments       = errors.New("no document source is configured")
)

const (
	InputsUnavailable = "inputs_unavailable"
	InputSuperseded   = "input_superseded"
)

type DocumentRef struct {
	Issuer   string
	Account  string
	Document string
	Period   string
	Revision int
	Currency string
}

type DocumentTotal struct {
	Total     string
	Manifest  uint64
	Content   string
	Artifact  string
	Extracted bool
	Lines     int
}

type DocumentLink struct {
	Period    string `json:"period,omitempty"`
	Manifest  uint64 `json:"manifest,omitempty"`
	Content   string `json:"content,omitempty"`
	Artifact  string `json:"artifact,omitempty"`
	Extracted bool   `json:"extracted,omitempty"`
	Lines     int    `json:"lines,omitempty"`
}

func (l *DocumentLink) valid() bool {
	return validID(l.Period) && l.Manifest >= 1 && validID(l.Content) && validID(l.Artifact) && l.Lines >= 0
}

func (l *DocumentLink) print() string {
	return join("document", l.Period, strconv.FormatUint(l.Manifest, 10), l.Content, l.Artifact, strconv.FormatBool(l.Extracted), strconv.Itoa(l.Lines))
}

func SumAmounts(profile decimal.Profile, texts []string) (string, bool) {
	if !profile.Valid() {
		return "", false
	}
	total := zero()
	for _, text := range texts {
		amount, parsed := parse(profile, text)
		if !parsed {
			return "", false
		}
		total.add(amount, 1)
	}
	if !total.fits(profile) {
		return "", false
	}
	return total.text(), true
}

type Documents interface {
	Total(workspaceID string, ref DocumentRef) (DocumentTotal, error)
	Line(workspaceID string, ref DocumentRef, key string) (DocumentLineRecord, error)
	OnPremises(issuer string) bool
}

type documentsBox struct{ documents Documents }

func (r *Registry) UseDocuments(documents Documents) error {
	if r == nil || !r.built || documents == nil {
		return ErrInvalid
	}
	if !r.documents.CompareAndSwap(nil, &documentsBox{documents: documents}) {
		return ErrConflict
	}
	return nil
}

func (r *Registry) source() Documents {
	if box := r.documents.Load(); box != nil {
		return box.documents
	}
	return nil
}

func (r *Registry) onPremises(issuer string) bool {
	source := r.source()
	return source != nil && source.OnPremises(issuer)
}

func (r *Registry) OpenDocument(spec RunSpec, period string) (State, error) {
	if _, err := r.tick(); err != nil {
		return "", err
	}
	source := r.source()
	if source == nil {
		return "", ErrNoDocuments
	}
	if spec.Basis != ProviderDocument || spec.Total != "" || !validID(spec.WorkspaceID) || !validID(period) || !validID(spec.Issuer) || !validID(spec.Account) || !validID(spec.Document) ||
		spec.Revision < 1 || !validCurrency(spec.Currency) {
		return "", ErrInvalid
	}
	if source.OnPremises(spec.Issuer) {
		return "", ErrOnPremises
	}
	got, err := source.Total(spec.WorkspaceID, DocumentRef{Issuer: spec.Issuer, Account: spec.Account, Document: spec.Document, Period: period, Revision: spec.Revision, Currency: spec.Currency})
	if err != nil {
		return "", err
	}
	spec.Total = got.Total
	return r.open(spec, &DocumentLink{Period: period, Manifest: got.Manifest, Content: got.Content, Artifact: got.Artifact, Extracted: got.Extracted, Lines: got.Lines})
}

func (r *Registry) RunDocument(workspaceID, id string) (*DocumentLink, error) {
	if _, err := r.tick(); err != nil {
		return nil, err
	}
	if !validID(workspaceID) || !validID(id) {
		return nil, ErrInvalid
	}
	ws := r.locked(workspaceID)
	if ws == nil {
		return nil, ErrNotFound
	}
	defer ws.mu.Unlock()
	held := ws.runs[id]
	if held == nil {
		return nil, ws.missing(id)
	}
	if held.link == nil {
		return nil, nil
	}
	copied := *held.link
	return &copied, nil
}

func (r *Registry) documentStanding(workspaceID, id string) string {
	ws := r.locked(workspaceID)
	if ws == nil {
		return ""
	}
	held := ws.runs[id]
	var link *DocumentLink
	var spec RunSpec
	if held != nil && held.link != nil {
		copied := *held.link
		link, spec = &copied, held.spec
	}
	ws.mu.Unlock()
	if link == nil {
		return ""
	}
	source := r.source()
	if source == nil {
		return InputsUnavailable
	}
	got, err := source.Total(workspaceID, DocumentRef{Issuer: spec.Issuer, Account: spec.Account, Document: spec.Document, Period: link.Period, Revision: spec.Revision, Currency: spec.Currency})
	switch {
	case errors.Is(err, ErrInputsUnavailable), errors.Is(err, ErrSyncRows):
		return InputsUnavailable
	case err != nil || got.Content != link.Content || got.Artifact != link.Artifact:
		return InputSuperseded
	}
	return ""
}
