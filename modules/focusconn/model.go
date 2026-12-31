package focusconn

import (
	"errors"
	"regexp"
	"time"
)

const (
	StateActive = "active"

	KindRegister = "register"
	KindResume   = "resume"
	KindCheck    = "check"

	GrainMonth          = "month"
	LatenessSeconds     = 604800
	MaxLatenessSeconds  = 604800
	ReplacementLimit    = 100
	MaxReplacementLimit = 100

	ScopeAccount      = "account"
	ScopeOrganization = "organization"

	TriggerPoll     = "poll"
	TriggerCheckNow = "check_now"

	Complete = "complete"
	Partial  = "partial"
	Awaiting = "awaiting"
	Denied   = "denied"
	Failed   = "failed"

	Registered = "registered"
	Duplicate  = "duplicate"
	Superseded = "superseded"
	Held       = "held"
	Refused    = "refused"

	ReasonMultipleFiles     = "multiple_files"
	ReasonNoRows            = "no_rows"
	ReasonReplacementLimit  = "replacement_limit"
	ReasonMappingNotAdopted = "mapping_not_adopted"
	ReasonNotConfigured     = "not_configured"
	ReasonInstallationKey   = "installation_key"
	ReasonManifestChanged   = "manifest_changed"
	ReasonReadFailed        = "read_failed"

	OverlapSameAccount  = "same_account"
	OverlapOrganization = "organization_scope"

	StatusWaiting   = "waiting_for_first_export"
	StatusReceiving = "receiving_data"
	StatusAttention = "needs_attention"

	MaxConnections = 100
	MaxChecks      = 50
	MaxFiles       = 16
	MaxReason      = 64

	QuickEvery = 15 * time.Second
	QuickFor   = 30 * time.Minute
	SlowEvery  = time.Hour
	GiveUp     = 7 * 24 * time.Hour

	idPrefix = "conn-"
)

var (
	ErrInvalid  = errors.New("the connection request is malformed")
	ErrNotFound = errors.New("no such connection in this workspace")
	ErrPending  = errors.New("a check is already requested for this connection")
	ErrLimit    = errors.New("the workspace holds the most connections allowed")
	ErrReplay   = errors.New("the operation does not continue the stored connection")
)

var (
	accountPattern = regexp.MustCompile(`^[0-9]{12}$`)
	localPattern   = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)
	idPattern      = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:-]{0,127}$`)
	periodPattern  = regexp.MustCompile(`^[0-9]{4}-(0[1-9]|1[0-2])$`)
	digestPattern  = regexp.MustCompile(`^[0-9a-f]{64}$`)
	reasonPattern  = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)
)

type OverlapError struct {
	Reason string
	With   string
}

func (e *OverlapError) Error() string {
	return "the account scope overlaps active connection " + e.With + " (" + e.Reason + ")"
}

type Request struct {
	Workspace     string
	Actor         string
	Setup         string
	SetupSeq      uint64
	Cloud         string
	Label         string
	Provider      string
	Account       string
	Scope         string
	SourceVersion string
	Target        string
	At            time.Time
}

type Connection struct {
	Workspace     string    `json:"workspace"`
	ID            string    `json:"id"`
	Setup         string    `json:"setup"`
	SetupSeq      uint64    `json:"setup_seq"`
	Cloud         string    `json:"cloud"`
	Label         string    `json:"label"`
	Provider      string    `json:"provider"`
	Account       string    `json:"account"`
	Scope         string    `json:"scope"`
	SourceVersion string    `json:"source_version"`
	Target        string    `json:"target"`
	Grain         string    `json:"grain"`
	Domains       []string  `json:"domains"`
	WindowStart   string    `json:"window_start"`
	Lateness      int64     `json:"lateness_seconds"`
	Replacements  int       `json:"replacement_limit"`
	RegisteredBy  string    `json:"registered_by"`
	RegisteredAt  time.Time `json:"registered_at"`
	State         string    `json:"state"`
}

type File struct {
	Name     string `json:"name"`
	SHA256   string `json:"sha256"`
	Bytes    int64  `json:"bytes"`
	Rows     int64  `json:"rows"`
	Artifact string `json:"artifact,omitempty"`
}

type Check struct {
	AssembledSHA256 string    `json:"assembled_sha256,omitempty"`
	At              time.Time `json:"at"`
	Started         time.Time `json:"started,omitempty"`
	Trigger         string    `json:"trigger"`
	Period          string    `json:"period"`
	Document        string    `json:"document,omitempty"`
	State           string    `json:"state"`
	Outcome         string    `json:"outcome,omitempty"`
	Reason          string    `json:"reason,omitempty"`
	Revision        int       `json:"revision,omitempty"`
	ExecutionID     string    `json:"execution_id,omitempty"`
	Manifest        string    `json:"manifest_sha256,omitempty"`
	Files           []File    `json:"files,omitempty"`
	FileCount       int       `json:"file_count,omitempty"`
	Rows            int64     `json:"rows,omitempty"`
	ExpectedRows    int64     `json:"expected_rows,omitempty"`
	Late            bool      `json:"late,omitempty"`
}

type Op struct {
	Kind       string      `json:"kind"`
	At         time.Time   `json:"at"`
	Workspace  string      `json:"workspace"`
	Connection string      `json:"connection"`
	Seq        uint64      `json:"seq"`
	Actor      string      `json:"actor"`
	Register   *Connection `json:"register,omitempty"`
	Check      *Check      `json:"check,omitempty"`
}

type Revision struct {
	FileCount   int       `json:"file_count,omitempty"`
	Document    string    `json:"document"`
	Period      string    `json:"period"`
	Revision    int       `json:"revision"`
	ExecutionID string    `json:"execution_id"`
	SHA256      string    `json:"sha256"`
	Rows        int64     `json:"rows"`
	Artifact    string    `json:"artifact"`
	At          time.Time `json:"at"`
	Late        bool      `json:"late,omitempty"`
}

type View struct {
	Observation  Check
	Connection   Connection
	Seq          uint64
	Status       string
	Stopped      bool
	NextCheck    time.Time
	LastChecked  time.Time
	ResumedAt    time.Time
	LastDelivery time.Time
	Checks       []Check
	Revisions    []Revision
	Held         []HeldRevision
}

type HeldRevision struct {
	Document    string
	Period      string
	Active      int
	Revision    int
	ExecutionID string
	Outcome     string
	Reason      string
	At          time.Time
}

type Due struct {
	Workspace  string
	Connection Connection
	Periods    []string
	Trigger    string
	At         time.Time
}
