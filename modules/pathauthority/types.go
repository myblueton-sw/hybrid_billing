package pathauthority

import "github.com/myblueton-sw/hybrid_billing/modules/internal/grantauthority"

var (
	ErrInvalid  = grantauthority.ErrInvalid
	ErrDenied   = grantauthority.ErrDenied
	ErrConflict = grantauthority.ErrConflict
	ErrNotFound = grantauthority.ErrNotFound
	ErrLimit    = grantauthority.ErrLimit
	ErrUnknown  = grantauthority.ErrUnknown
)

const (
	Console           = "console_ceiling"
	Human             = "human_grant"
	Pending           = "pending"
	Applied           = "applied"
	ActiveGrant       = "active"
	RevokedGrant      = "revoked"
	ExpiredGrant      = "expired"
	ImportSources     = "import-sources"
	VerifyExtractions = "verify-extractions"
	PublishInputs     = "publish-inputs"
	DeclareMappings   = "declare-mappings"
	AdoptMappings     = "adopt-mappings"
	RunNormalization  = "run-normalization"
	RunReconciliation = "run-reconciliation"
	GrantPrefix       = "path-grant-"
)

func Capabilities() []string {
	return []string{ImportSources, VerifyExtractions, PublishInputs, DeclareMappings, AdoptMappings, RunNormalization, RunReconciliation}
}

type Limits = grantauthority.Limits
type Spec = grantauthority.Spec
type Proposal = grantauthority.Proposal
type Intent = grantauthority.Intent
type Effect = grantauthority.Effect
type Authority = grantauthority.Authority
type Targets = grantauthority.Targets
type Effects = grantauthority.Effects
type Decision = grantauthority.Decision
type Record = grantauthority.Record
type Registry = grantauthority.Registry
