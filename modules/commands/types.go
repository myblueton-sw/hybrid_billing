package commands

import (
	"errors"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/gate"
)

var (
	ErrInvalid     = errors.New("definition or limits are incomplete or inconsistent")
	ErrConflict    = errors.New("command identifier is already registered")
	ErrUnavailable = errors.New("command registry is unavailable")
)

type Code string

const (
	Unauthenticated       Code = "unauthenticated"
	PermissionDenied      Code = "permission_denied"
	SelfApprovalDenied    Code = "self_approval_denied"
	RevisionConflict      Code = "revision_conflict"
	IdempotencyConflict   Code = "idempotency_conflict"
	InvalidRequest        Code = "invalid_request"
	InvalidStage          Code = "invalid_stage"
	PrerequisiteFailed    Code = "prerequisite_failed"
	UnsupportedCommand    Code = "unsupported_command"
	UnsupportedCapability Code = "unsupported_capability"
	AuthorityUnavailable  Code = "authority_unavailable"
	DependencyUnavailable Code = "dependency_unavailable"
	InternalError         Code = "internal_error"
	RateLimited           Code = "rate_limited"
	IdempotencyKeyExpired Code = "idempotency_key_expired"

	AuthorityEpochConflict      Code = "authority_epoch_conflict"
	ApprovalStale               Code = "approval_stale"
	EvidenceStale               Code = "evidence_stale"
	IndependentApprovalRequired Code = "independent_approval_required"
	NotCancellable              Code = "not_cancellable"
	RetryNotSafe                Code = "retry_not_safe"
)

type NextAction string

const (
	NextNone      NextAction = "none"
	NextAnswer    NextAction = "obtain_new_access_answer"
	NextInspect   NextAction = "inspect_current_state"
	NextCorrect   NextAction = "correct_request"
	NextRetry     NextAction = "retry_later"
	NextOperation NextAction = "inspect_operation"
)

type errorRule struct {
	status int
	retry  bool
	next   NextAction
}

var errorRules = map[Code]errorRule{
	Unauthenticated:       {401, false, NextAnswer},
	PermissionDenied:      {403, false, NextNone},
	SelfApprovalDenied:    {403, false, NextNone},
	RevisionConflict:      {409, false, NextInspect},
	IdempotencyConflict:   {409, false, NextInspect},
	InvalidRequest:        {422, false, NextCorrect},
	InvalidStage:          {422, false, NextCorrect},
	PrerequisiteFailed:    {422, false, NextCorrect},
	UnsupportedCommand:    {404, false, NextNone},
	UnsupportedCapability: {501, false, NextNone},
	AuthorityUnavailable:  {503, true, NextRetry},
	DependencyUnavailable: {503, true, NextRetry},
	InternalError:         {500, false, NextNone},
	RateLimited:           {429, true, NextRetry},
	IdempotencyKeyExpired: {409, false, NextInspect},

	AuthorityEpochConflict:      {409, false, NextInspect},
	ApprovalStale:               {409, false, NextInspect},
	EvidenceStale:               {409, false, NextInspect},
	IndependentApprovalRequired: {422, false, NextCorrect},
	NotCancellable:              {422, false, NextNone},
	RetryNotSafe:                {422, false, NextNone},
}

var handlerCodes = map[Code]bool{
	UnsupportedCapability: true, InvalidStage: true, RevisionConflict: true, PrerequisiteFailed: true,
	DependencyUnavailable: true, PermissionDenied: true, InvalidRequest: true, SelfApprovalDenied: true,
	AuthorityEpochConflict: true, ApprovalStale: true, EvidenceStale: true, IndependentApprovalRequired: true, AuthorityUnavailable: true,
	NotCancellable: true, RetryNotSafe: true,
}

var declarable = map[Code]bool{SelfApprovalDenied: true, AuthorityEpochConflict: true, ApprovalStale: true, EvidenceStale: true, IndependentApprovalRequired: true,
	NotCancellable: true, RetryNotSafe: true}

func declares(definition Definition, code Code) bool {
	for _, c := range definition.Refusals {
		if c == code {
			return true
		}
	}
	return false
}

type Error struct {
	Code       Code
	Status     int
	Retry      bool
	Next       NextAction
	Request    string
	Fields     []string
	Operation  string
	RetryAfter time.Duration
}

type Failure struct {
	Code   Code
	Fields []string
}

func (f *Failure) Error() string { return string(f.Code) }

func Fail(code Code, fields ...string) error {
	return &Failure{Code: code, Fields: append([]string(nil), fields...)}
}

type FieldType string

const (
	ID        FieldType = "id"
	Decimal   FieldType = "decimal"
	Integer   FieldType = "integer"
	Boolean   FieldType = "boolean"
	Text      FieldType = "text"
	Timestamp FieldType = "timestamp"
	Enum      FieldType = "enum"
)

type Field struct {
	Name     string
	Type     FieldType
	Required bool
	Values   []string
}

type Permission struct {
	Action gate.Action
	Kind   string
	Fields []string
}

type Resolution int

const (
	NotFound Resolution = iota
	Found
	Unavailable
)

type Target struct {
	CustomerID    string
	LegalEntityID string
	ContractID    string
	Month         gate.Month
	HasMonth      bool
	Revision      string
	AuthorID      string
	Key           string
}

type Context struct {
	Workspace string
	User      string
	Client    string
	Operation string
	Request   string
	Target    string
	Key       string
	Resolved  string
	Expected  string
	Rationale string
	Fields    map[string]string
	At        time.Time
}

type Outcome struct {
	Accepted       bool
	JobID          string
	ResultRevision string
	BusinessState  string
	Fields         map[string]string
}

type Handler interface {
	Resolve(workspace, target string) (Target, Resolution)
	Apply(Context) (Outcome, error)
}

type Definition struct {
	ID         string
	Permission Permission
	Approval   bool
	Author     bool
	Mutating   bool
	Rationale  bool
	Fields     []Field
	Refusals   []Code
	Reasons    []string
	Handler    Handler
}

type Value struct {
	Name  string
	Value string
}

type Call struct {
	Answer    gate.Answer
	Client    string
	Request   string
	Command   string
	Target    string
	Key       string
	Expected  string
	Rationale string
	Fields    []Value
}

type Status string

const (
	Completed Status = "completed"
	Accepted  Status = "accepted"
)

type Result struct {
	Err       *Error
	Status    Status
	Request   string
	Operation string
	Target    string
	Revision  string
	State     string
	Job       string
	Fields    map[string]string
	AsOf      time.Time
	Replay    bool
}

type Limits struct {
	Fields              int
	Value               int
	Rationale           int
	Operations          int
	Journal             int
	Workspaces          int
	Users               int
	WorkspaceJournal    int
	UserJournal         int
	WorkspaceOperations int
	UserOperations      int
	Replay              time.Duration
	Retention           time.Duration
	Burst               int
	Refill              time.Duration
}

const (
	minReplay    = time.Minute
	maxReplay    = 30 * 24 * time.Hour
	minRetention = time.Hour
	maxRetention = 3650 * 24 * time.Hour
	maxBurst     = 100000
	minRefill    = time.Millisecond
	maxRefill    = time.Hour
)

func within(count, share, bound int) bool {
	return count <= bound/share
}

func (e *Error) RetryAfterMillis() int64 {
	if e.RetryAfter <= 0 {
		return 0
	}
	return int64((e.RetryAfter + time.Millisecond - 1) / time.Millisecond)
}

func (l Limits) valid() bool {
	for _, value := range []int{l.Fields, l.Value, l.Rationale, l.Operations, l.Journal, l.Workspaces, l.Users, l.WorkspaceJournal, l.UserJournal,
		l.WorkspaceOperations, l.UserOperations, l.Burst} {
		if value < 1 {
			return false
		}
	}
	return within(l.Workspaces, l.WorkspaceJournal, l.Journal) && within(l.Workspaces, l.WorkspaceOperations, l.Operations) &&
		within(l.Users, l.UserJournal, l.WorkspaceJournal) && within(l.Users, l.UserOperations, l.WorkspaceOperations) &&
		l.Replay >= minReplay && l.Replay <= maxReplay && l.Retention >= minRetention && l.Retention <= maxRetention && l.Retention >= l.Replay &&
		l.Burst <= maxBurst && l.Refill >= minRefill && l.Refill <= maxRefill
}

const Marker = "not_recorded"

type Record struct {
	Sequence  uint64
	At        time.Time
	Request   string
	Command   string
	User      string
	Client    string
	Workspace string
	Target    string
	Outcome   string
	Operation string
	Replay    bool
	Digest    string
}

type Entry struct {
	ID         string
	Permission Permission
	Approval   bool
	Author     bool
	Mutating   bool
	Rationale  bool
	Fields     []Field
	Refusals   []Code
	Reasons    []string
	Supported  bool
}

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

func marked(value string) string {
	if validID(value) {
		return value
	}
	return Marker
}
