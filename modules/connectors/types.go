package connectors

import (
	"errors"
	"math"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/trust"
)

var (
	ErrInvalid  = errors.New("request is incomplete or malformed")
	ErrNotFound = errors.New("collection or subject does not exist in this workspace")
	ErrConflict = errors.New("request conflicts with what is stored")
	ErrRejected = errors.New("the state of the collection or capability does not allow this step")
	ErrLimit    = errors.New("a configured limit is exceeded")
)

const maxIDBytes = 128

func validID(id string) bool {
	if id == "" || len(id) > maxIDBytes {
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

func validChecksum(sum string) bool {
	if len(sum) < 8 || len(sum) > 128 {
		return false
	}
	for index := 0; index < len(sum); index++ {
		c := sum[index]
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
			return false
		}
	}
	return true
}

type Operation string

const (
	Discover           Operation = "discover"
	ValidateConnection Operation = "validate_connection"
	FetchCosts         Operation = "fetch_costs"
	FetchInvoices      Operation = "fetch_invoices"
	Checkpoint         Operation = "checkpoint"
	FetchVMHistory     Operation = "fetch_vm_history"
)

func (o Operation) fetches() bool { return o == FetchCosts || o == FetchInvoices }

func (o Operation) collects() bool { return o.fetches() || o == FetchVMHistory }

func (o Operation) known() bool {
	return o.collects() || o == Discover || o == ValidateConnection || o == Checkpoint
}

type Kind string

const (
	ProviderOriginal Kind = "provider_original"
	ProForma         Kind = "pro_forma"
	DistributorSales Kind = "distributor_sales"
	NoKind           Kind = "none"
	SourceHistory    Kind = "source_history"
)

func (k Kind) data() bool { return k == ProviderOriginal || k == ProForma || k == DistributorSales }

func (k Kind) collected() bool { return k.data() || k == SourceHistory }

func paired(operation Operation, kind Kind) bool {
	switch {
	case !operation.known():
		return false
	case operation.fetches():
		return kind.data()
	case operation == FetchVMHistory:
		return kind == SourceHistory
	}
	return kind == NoKind
}

type Condition struct {
	Contract string
	Region   string
	Source   string
}

func (c Condition) valid() bool { return validID(c.Contract) && validID(c.Region) && validID(c.Source) }

type Support string

const (
	Verified    Support = "verified"
	Simulated   Support = "simulated"
	Limited     Support = "limited"
	Unsupported Support = "unsupported"
)

type Level string

const (
	LevelSimulated  Level = "simulated"
	LevelSandbox    Level = "sandbox"
	LevelProduction Level = "production"
)

const (
	SimulatorVerifier        = "system:sourcesim"
	VCenterSimulatorVerifier = "system:vcentersim"
	VCenterSimulatorProvider = "synthetic-vcenter"
)

func simulatorVerifier(verifier string) bool {
	return verifier == SimulatorVerifier || verifier == VCenterSimulatorVerifier
}

func verifierOf(provider string) string {
	if provider == VCenterSimulatorProvider {
		return VCenterSimulatorVerifier
	}
	return SimulatorVerifier
}

type Evidence struct {
	Level          Level
	Reference      string
	Verifier       string
	ProductVersion string
	CheckedAt      time.Time
	ValidUntil     time.Time
}

func (e Evidence) valid(state Support) bool {
	if state == Unsupported {
		return e == Evidence{}
	}
	if !validID(e.Reference) || !validID(e.Verifier) || !validID(e.ProductVersion) || e.CheckedAt.IsZero() || !e.ValidUntil.After(e.CheckedAt) {
		return false
	}
	if state == Simulated {
		return e.Level == LevelSimulated
	}
	return e.Level == LevelSandbox || e.Level == LevelProduction
}

func (e Evidence) normal() Evidence {
	if !e.CheckedAt.IsZero() {
		e.CheckedAt = e.CheckedAt.UTC().Round(0)
	}
	if !e.ValidUntil.IsZero() {
		e.ValidUntil = e.ValidUntil.UTC().Round(0)
	}
	return e
}

type Capability struct {
	Provider    string
	Version     string
	Operation   Operation
	Kind        Kind
	Condition   Condition
	State       Support
	Evidence    Evidence
	Reason      string
	Alternative string
}

func (c Capability) valid() bool {
	if !validID(c.Provider) || !validID(c.Version) || !paired(c.Operation, c.Kind) || !c.Condition.valid() || !c.Evidence.valid(c.State) {
		return false
	}
	switch c.State {
	case Verified, Simulated:
		return c.Reason == "" && c.Alternative == ""
	case Limited:
		return validID(c.Reason) && c.Alternative == ""
	case Unsupported:
		return validID(c.Reason) && (c.Alternative == "" || validID(c.Alternative))
	}
	return false
}

type Answer string

const (
	Allowed           Answer = "allowed"
	AnswerSimulated   Answer = "simulated"
	AnswerLimited     Answer = "limited"
	AnswerUnsupported Answer = "unsupported"
	Expired           Answer = "expired"
	Unknown           Answer = "unknown"
)

type Mode string

const (
	ModeProvider  Mode = "provider"
	ModeSynthetic Mode = "synthetic"
)

func (m Mode) known() bool { return m == ModeProvider || m == ModeSynthetic }

const (
	ReasonVerificationDisabled = "verification_disabled"
	ReasonUnregistered         = "simulator_unregistered"
	ReasonDigestMismatch       = "digest_mismatch"
	ReasonVerifierMismatch     = "verifier_mismatch"
	ReasonEvidenceExpired      = "evidence_expired"
	ReasonValidityExceeded     = "validity_exceeded"
	ReasonCheckedLater         = "checked_after_now"
	ReasonClockBack            = "clock_went_back"
	ReasonTrustUnapproved      = "trust_connection_unapproved"
	ReasonTrustOnSynthetic     = "trust_connection_on_synthetic"
	ReasonSimulatorProvider    = "simulator_provider_in_provider_mode"
	ReasonUnknownProfile       = "unknown_profile"
	ReasonProfileMismatch      = "profile_mismatch"
	ReasonRevisionUndecided    = "revision_rule_undecided"
	ReasonBroadCredential      = "broad_credential"
	ReasonSecondProvider       = "second_provider"
	ReasonBindingRetired       = "binding_retired"
	ReasonMemberOutside        = "member_outside_parent"
	ReasonOutsideRelationship  = "period_outside_relationship"
	ReasonScopeUnbound         = "scope_not_bound"
	ReasonWrongRole            = "wrong_role"
	ReasonWrongContract        = "wrong_contract"
	ReasonWrongSourceKind      = "wrong_source_kind"
	ReasonValidationRepeated   = "validation_repeated"
	ReasonSourceBoundElsewhere = "source_bound_elsewhere"
)

type Refusal struct {
	Reason      string
	Answer      Answer
	Alternative string
}

func (e Refusal) Error() string { return ErrRejected.Error() + ": " + e.Reason }

func (e Refusal) Unwrap() error { return ErrRejected }

const (
	MinValidity = 24 * time.Hour
	MaxValidity = 3650 * 24 * time.Hour
)

type SubjectKey string

const (
	KeySource     SubjectKey = "source"
	KeyConnection SubjectKey = "connection"
)

const (
	MinValidateAttempts = 1
	MaxValidateAttempts = 20
)

type TrustConnections interface {
	ConnectionOf(workspace, id string) (trust.ConnectionView, error)
}

type Config struct {
	Simulators       map[string]string
	AllowVerified    bool
	Validity         time.Duration
	SubjectKey       SubjectKey
	ValidateAttempts int
	Trust            TrustConnections
	Profiles         []Profile
	CountStale       bool
	CountWithdrawn   bool
}

func validDigest(sum string) bool { return len(sum) == sha256Hex && validChecksum(sum) }

const sha256Hex = 64

func (c Config) valid() bool {
	if c.Validity < MinValidity || c.Validity > MaxValidity || (c.SubjectKey != KeySource && c.SubjectKey != KeyConnection) {
		return false
	}
	if c.ValidateAttempts < MinValidateAttempts || c.ValidateAttempts > MaxValidateAttempts {
		return false
	}
	for provider, digest := range c.Simulators {
		if !validID(provider) || !validDigest(digest) {
			return false
		}
	}
	return true
}

const (
	GapCapability = "capability_changed"
	GapManifest   = "no_manifest"
	GapMissing    = "part_missing"
	GapMismatched = "part_mismatched"
	GapChain      = "chain_unfinished"
	GapTotals     = "totals_differ"
	counterCap    = 1 << 20
)

type Permission struct {
	Answer      Answer
	Reason      string
	Alternative string
	Revision    uint64
}

type Subject struct {
	WorkspaceID   string
	Provider      string
	Mode          Mode
	SourceAccount string
	ScopeID       string
	Operation     Operation
	Kind          Kind
	PeriodStart   time.Time
	PeriodEnd     time.Time
	Connection    string
}

func (s Subject) valid() bool {
	return validID(s.WorkspaceID) && validID(s.Provider) && s.Mode.known() && validID(s.SourceAccount) && validID(s.ScopeID) && s.Operation.collects() && paired(s.Operation, s.Kind) &&
		!s.PeriodStart.IsZero() && s.PeriodEnd.After(s.PeriodStart) && (s.Connection == "" || validID(s.Connection))
}

func (s Subject) normal() Subject {
	s.PeriodStart, s.PeriodEnd = instant(s.PeriodStart), instant(s.PeriodEnd)
	return s
}

func instant(t time.Time) time.Time {
	if t.IsZero() {
		return time.Time{}
	}
	return t.UTC().Round(0)
}

type Shape string

const (
	Files Shape = "files"
	Pages Shape = "pages"
)

type Spec struct {
	ID          string
	WorkspaceID string
	Connection  string
	Operation   Operation
	Kind        Kind
	ScopeID     string
	PeriodStart time.Time
	PeriodEnd   time.Time
	Version     string
	Revision    uint64
	Shape       Shape
	Cursor      string
}

func (s Spec) normal() Spec {
	s.PeriodStart, s.PeriodEnd = instant(s.PeriodStart), instant(s.PeriodEnd)
	return s
}

func (s Spec) valid() bool {
	if !validID(s.ID) || !validID(s.WorkspaceID) || !validID(s.Connection) || !s.Operation.collects() || !paired(s.Operation, s.Kind) || !validID(s.ScopeID) || !validID(s.Version) || s.Revision == 0 {
		return false
	}
	if s.PeriodStart.IsZero() || !s.PeriodEnd.After(s.PeriodStart) || s.Operation == FetchVMHistory && s.Shape != Pages {
		return false
	}
	return (s.Shape == Files && s.Cursor == "") || (s.Shape == Pages && validID(s.Cursor))
}

type State string

const (
	Collecting   State = "collecting"
	Interrupted  State = "interrupted"
	Completed    State = "completed"
	Superseded   State = "superseded"
	Inconsistent State = "inconsistent"
	Abandoned    State = "abandoned"
	Retired      State = "retired"
)

func (s State) running() bool { return s == Collecting || s == Interrupted }

type Origin string

const (
	SourceListed   Origin = "source_listed"
	AdapterDerived Origin = "adapter_derived"
)

type Part struct {
	ID       string
	Bytes    int64
	Rows     int64
	Checksum string
}

type LossReason string

const (
	PermissionWithdrawn LossReason = "permission_withdrawn"
	CredentialExpired   LossReason = "credential_expired"
	ConnectionDisabled  LossReason = "connection_disabled"
	ProcessRestarted    LossReason = "process_restarted"
)

func (r LossReason) known() bool {
	return r == PermissionWithdrawn || r == CredentialExpired || r == ConnectionDisabled || r == ProcessRestarted
}

type AbandonReason string

const (
	CapabilityChanged AbandonReason = "capability_changed"
	CursorExpired     AbandonReason = "cursor_expired"
	LimitReached      AbandonReason = "limit_reached"
	PartUnverifiable  AbandonReason = "part_unverifiable"
	ByOperator        AbandonReason = "operator"
	BindingRetired    AbandonReason = "binding_retired"
	Restarted         AbandonReason = "restarted"
)

func (r AbandonReason) known() bool {
	return r == CapabilityChanged || r == CursorExpired || r == LimitReached || r == PartUnverifiable || r == ByOperator || r == BindingRetired || r == Restarted
}

type RetireReason string

const (
	RetireConflict     RetireReason = "conflict"
	CapabilityWithdrew RetireReason = "capability_withdrawn"
	WrongSource        RetireReason = "wrong_source"
	RetireByOperator   RetireReason = "operator"
)

func (r RetireReason) known() bool {
	return r == RetireConflict || r == CapabilityWithdrew || r == WrongSource || r == RetireByOperator
}

type Gap struct {
	What string
	Part string
}

type Totals struct {
	Units int
	Bytes int64
	Rows  int64
}

type PartView struct {
	Part       Part
	Verified   bool
	Mismatches int
	Last       Part
}

type CollectionView struct {
	Held          bool
	Spec          Spec
	Subject       Subject
	Provider      string
	Condition     Condition
	Mode          Mode
	State         State
	Capability    uint64
	Origin        Origin
	Declared      bool
	Parts         []PartView
	Pages         int
	Waiting       string
	Ended         bool
	Interruption  uint64
	LossReason    LossReason
	AbandonReason AbandonReason
	RetireReason  RetireReason
	Throttles     int
	LastWait      time.Duration
	Totals        Totals
	Digest        string
	Empty         bool
	Completion    uint64
	Contradiction string
	Started       time.Time
	Changed       time.Time
}

type Standing string

const (
	Duplicate   Standing = "duplicate"
	Conflicting Standing = "conflicting"
	Newer       Standing = "newer"
	Older       Standing = "older"
	Candidate   Standing = "candidate"
	IsRetired   Standing = "retired"
)

type Other struct {
	ID           string
	Standing     Standing
	Revision     uint64
	Digest       string
	Empty        bool
	Origin       Origin
	RetireReason RetireReason
}

type EffectiveView struct {
	Collection  *CollectionView
	Mode        Mode
	Countable   bool
	Pointer     uint64
	Moved       time.Time
	Known       uint64
	Stale       bool
	Present     Permission
	Others      []Other
	Corrections []CorrectionView
	Covered     bool
	CoveredBy   string
	Overlapping []string
}

type Limits struct {
	Capabilities int
	Collections  int
	Parts        int
	Pages        int
	MaxBytes     int64
	MaxRows      int64
	MaxWait      time.Duration
}

func (l Limits) valid() bool {
	if l.Capabilities <= 0 || l.Collections <= 0 || l.Parts <= 0 || l.Pages <= 0 || l.MaxBytes <= 0 || l.MaxRows <= 0 || l.MaxWait <= 0 {
		return false
	}
	units := int64(max(l.Parts, l.Pages))
	return l.MaxBytes <= math.MaxInt64/units && l.MaxRows <= math.MaxInt64/units
}
