package pricingpolicy

import (
	"errors"
	"sync"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/rating"
	"github.com/myblueton-sw/hybrid_billing/packages/primitives/decimal"
)

var (
	ErrInvalid  = errors.New("invalid synthetic pricing policy")
	ErrNotFound = errors.New("pricing policy not found")
	ErrConflict = errors.New("pricing policy evidence conflicts")
	ErrRejected = errors.New("pricing policy action refused")
	ErrLimit    = errors.New("pricing policy capacity reached")
)

const (
	Pending       = "pending"
	Approved      = "approved"
	Revoked       = "revoked"
	Superseded    = "superseded"
	KindPolicy    = "policy"
	KindTemplate  = "template"
	KindBinding   = "binding"
	ProposeAction = "pricing_policy.propose"
	ApproveAction = "pricing_policy.approve"
	RevokeAction  = "pricing_policy.revoke"
	UseAction     = "pricing_policy.use"
	Schema        = "synthetic_pricing_policy_v1"
	MaxBytes      = 1 << 20
)

type Scope struct{ Workspace, Customer, Entity, Contract, BillingProfile string }
type Target struct {
	ContractRevision, BillingRevision uint64
	Currency                          string
	Path                              rating.Path
	Fingerprint                       string
}
type Spec struct {
	Mode     string
	Scope    Scope
	From, To time.Time
	Policy   rating.Policy
	Profile  decimal.ProfileSpec
	Limits   rating.Limits
}
type Ref struct {
	ID     string
	Number int `json:",omitzero"`
	Digest string
}
type Guards struct {
	Types     []rating.Type
	Discounts int
	Quanta    map[string]string
}
type BindingMapping struct {
	Provider, SourceVersion, MappingRevision string
	Accounts                                 []string
	Fields                                   map[string]string
	Classes                                  map[string]rating.Class
	Usage, Outcome                           string `json:",omitzero"`
}
type Proposal struct {
	Schema, Algorithm, ID, Proposer, Rationale string
	Spec                                       Spec
	Target                                     Target
	Kind                                       string          `json:",omitzero"`
	Family                                     string          `json:",omitzero"`
	Number                                     int             `json:",omitzero"`
	Supersedes                                 *Ref            `json:",omitzero"`
	Template                                   *Ref            `json:",omitzero"`
	Binding                                    *BindingMapping `json:",omitzero"`
	Guards                                     *Guards         `json:",omitzero"`
}
type Draft struct {
	Kind, Family string
	Supersedes   *Ref
	Template     *Ref
	Spec         Spec
	Binding      *BindingMapping
	Guards       Guards
}
type Run struct {
	ID                                                string
	Closed, Effective                                 bool
	Provider, Account, SourceVersion, MappingRevision string
	From, To                                          time.Time
}
type BindingLink struct {
	Scope    Scope
	Binding  Ref
	Run      string
	Account  string
	From, To time.Time
	Actor    string
	At       time.Time
}
type Decision struct {
	Actor, Rationale string
	At               time.Time
}
type Record struct {
	Proposal             Proposal
	Digest, State        string
	ProposedAt           time.Time
	Approval, Revocation *Decision
	Until                time.Time `json:",omitzero"`
	SupersededBy         *Ref      `json:",omitzero"`
}
type Authority interface {
	Check(Scope, string, string) error
}
type Targets interface {
	Current(Scope, time.Time, time.Time) (Target, error)
}
type Formulas interface {
	Revisions(workspace string, profile decimal.Profile, policy rating.Policy) ([]rating.FormulaRevision, error)
}
type Cycles interface {
	Starts(scope Scope, day time.Time) (bool, error)
	Period(scope Scope, from, to time.Time) (bool, error)
}
type Registry struct {
	mu        sync.Mutex
	records   map[[2]string]Record
	authority Authority
	targets   Targets
	formulas  Formulas
	cycles    Cycles
	links     []BindingLink
	clock     func() time.Time
	last      time.Time
	limit     int
	recorder  Recorder
	failed    bool
	restored  bool
	replaying bool
	mismatch  bool
	pending   *Op
	replayAt  time.Time
}
