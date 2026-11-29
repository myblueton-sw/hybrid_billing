package sourceenvelope

import (
	"errors"
	"strings"
	"time"

	"github.com/myblueton-sw/hybrid_billing/packages/primitives/decimal"
)

var (
	ErrInvalid  = errors.New("an envelope field is missing or malformed")
	ErrNotFound = errors.New("the envelope does not exist for this workspace and source")
	ErrConflict = errors.New("another envelope is already recorded under this identifier")
	ErrRejected = errors.New("a recorded state or rule refuses this envelope")
	ErrLimit    = errors.New("a configured limit is exceeded")
	ErrBlocked  = errors.New("the rule this request needs is not decided in planning")
)

const (
	maxIDBytes       = 128
	maxSourceBytes   = 256
	maxRevisionBytes = 20
	maxScopes        = 64
	maxWorkspaces    = 100000
	maxSources       = 10000
	maxEnvelopes     = 10000000
	maxCorrections   = 10000000

	ClassMeter    = "meter"
	ClassRequest  = "request"
	ClassWorkload = "workload"
	ClassCost     = "cost"

	KindCumulative = "cumulative"
	KindInterval   = "interval"
	KindInstant    = "instant"

	CostFinal       = "final"
	CostProvisional = "provisional"

	DecisionStored    = "stored"
	DecisionDuplicate = "duplicate"

	ApplicationBlocked = "blocked"

	ReasonTenantMismatch      = "tenant_mismatch"
	ReasonSourceMismatch      = "source_mismatch"
	ReasonScopeMismatch       = "scope_mismatch"
	ReasonUnknownPredecessor  = "unknown_predecessor"
	ReasonAlreadySuperseded   = "already_superseded"
	ReasonSelfCorrection      = "self_correction"
	ReasonIdentityChanged     = "correction_identity_changed"
	ReasonRevisionNotNewer    = "correction_revision_not_newer"
	ReasonMeasurementMismatch = "measurement_kind_mismatch"

	RuleDataGrace       = "data_grace_period"
	RuleCalculationLock = "calculation_lock"
	RuleIssuanceLock    = "issuance_lock"
	RuleLateData        = "late_data_after_confirmation"
	RuleUnitConversion  = "unit_conversion"
)

var applicationRules = []string{RuleDataGrace, RuleCalculationLock, RuleIssuanceLock, RuleLateData}

type FieldError struct {
	Field string
}

func (e FieldError) Error() string { return ErrInvalid.Error() + ": " + e.Field }

func (e FieldError) Unwrap() error { return ErrInvalid }

type Refusal struct {
	Reason string
}

func (e Refusal) Error() string { return ErrRejected.Error() + ": " + e.Reason }

func (e Refusal) Unwrap() error { return ErrRejected }

type Blocked struct {
	Rules []string
}

func (e Blocked) Error() string { return ErrBlocked.Error() + ": " + strings.Join(e.Rules, ",") }

func (e Blocked) Unwrap() error { return ErrBlocked }

type Limits struct {
	Workspaces  int
	Sources     int
	Envelopes   int
	Corrections int
}

type Config struct {
	Profile decimal.Profile
	Now     func() time.Time
}

type Connection struct {
	ID        string
	Workspace string
	Source    string
	Scopes    []string
}

type Envelope struct {
	Workspace        string
	Scope            string
	Class            string
	MeasurementKind  string
	SourceID         string
	SourceEventID    string
	SchemaVersion    string
	ResourceID       string
	MeterID          string
	EventTime        string
	PeriodStart      string
	PeriodEnd        string
	Quantity         string
	Unit             string
	Quality          string
	SourceRevision   string
	RequestID        string
	AttemptID        string
	WorkloadID       string
	Amount           string
	Currency         string
	CostOrigin       string
	CostStatus       string
	SupersedesID     string
	CorrectionReason string
}

type View struct {
	Envelope     Envelope
	Revision     uint64
	Digest       [32]byte
	Connection   string
	ReceivedAt   time.Time
	SupersededBy string
	Current      bool
	Application  string
	Blocked      []string
}

type Reception struct {
	Decision string
	View     View
}
