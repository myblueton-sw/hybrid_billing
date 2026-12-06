package claims

import (
	"errors"
	"time"
)

var (
	ErrInvalid  = errors.New("a request or an input is incomplete or malformed")
	ErrNotFound = errors.New("what the request names does not exist in this workspace")
	ErrConflict = errors.New("another fact is already recorded under this identifier")
	ErrRejected = errors.New("a recorded state or rule refuses this request")
	ErrLimit    = errors.New("a configured limit or bound is exceeded")
)

const (
	maxIDBytes       = 128
	maxNumberBytes   = 64
	maxLifetime      = 86400
	maxInstances     = 1000
	applicationLabel = "billing_application_v1"
	identityLabel    = "billing_application_id_v1"
	eligibilityLabel = "billing_eligibility_v1"
	reversalLabel    = "billing_reversal_v1"
	holdLabel        = "billing_hold_v1"
	defaultHolds     = 100000
)

const (
	PathDirect = "direct"
	PathResale = "resale"

	KindCSPUsage   = "csp_usage"
	KindMSPService = "msp_service"
	KindOther      = "other"

	RoutePlatform = "platform"
	RouteExternal = "external_order"
	RouteUnknown  = "unknown"

	CorrectsApplication = "application"
	CorrectsReversal    = "reversal"

	ModeInterval = "interval"
	ModeSource   = "source"

	StateReserved  = "reserved"
	StateConfirmed = "confirmed"
	StateReleased  = "released"
	StateReplaced  = "replaced"
	StateExpired   = "expired"
	StateReversed  = "reversed"
	StatePending   = "pending"

	OriginExternal = "external"

	HoldRouteUnknown  = "route_unknown"
	HoldClaimConflict = "claim_conflict"
	HoldHeld          = "held"
	HoldResolved      = "resolved"

	DismissalPending   = "pending"
	DismissalEffective = "effective"

	ReversalPending   = "pending"
	ReversalEffective = "effective"
	ReversalCancelled = "cancelled"

	ReasonNoEligibility      = "no_eligibility"
	ReasonNotEligible        = "not_eligible"
	ReasonUnknownInstance    = "unknown_instance"
	ReasonRoutedExternally   = "routed_externally"
	ReasonRouteUnknown       = "route_unknown"
	ReasonModeMismatch       = "mode_mismatch"
	ReasonCurrencyMismatch   = "currency_mismatch"
	ReasonAlreadyClaimed     = "already_claimed"
	ReasonCapacityMismatch   = "capacity_mismatch"
	ReasonSourceInOtherScope = "source_in_other_scope"
	ReasonCapacityExceeded   = "capacity_exceeded"
	ReasonUsageRestated      = "usage_restated"
)

var (
	paths  = map[string]bool{PathDirect: true, PathResale: true}
	kinds  = map[string]bool{KindCSPUsage: true, KindMSPService: true, KindOther: true}
	routes = map[string]bool{RoutePlatform: true, RouteExternal: true, RouteUnknown: true}
	modes  = map[string]bool{ModeInterval: true, ModeSource: true}
)

type Component struct {
	ID        string        `json:"id"`
	Kind      string        `json:"kind"`
	Billable  bool          `json:"billable"`
	Route     string        `json:"route"`
	Reference string        `json:"reference,omitzero"`
	Instances []string      `json:"instances"`
	Rules     []RuleBinding `json:"rules,omitzero"`
}

type RuleBinding struct {
	Rule     string `json:"rule"`
	Instance string `json:"instance"`
}

type Revision struct {
	From       string      `json:"from"`
	To         string      `json:"to"`
	Path       string      `json:"path"`
	Components []Component `json:"components"`
}

type EligibilityView struct {
	Contract    string
	Number      int
	Revision    Revision
	EffectiveTo string
	Author      string
	Approver    string
	Digest      string
	WrittenAt   time.Time
	ApprovedAt  time.Time
	WithdrawnBy string
	WithdrawnAt time.Time
}

type Scope struct {
	Contract  string `json:"contract"`
	Component string `json:"component"`
	Instance  string `json:"instance"`
}

type Application struct {
	ID           string `json:"id"`
	Scope        Scope  `json:"scope"`
	Start        string `json:"start"`
	End          string `json:"end"`
	Mode         string `json:"mode"`
	Source       string `json:"source,omitzero"`
	CapQuantity  string `json:"cap_quantity,omitzero"`
	CapAmount    string `json:"cap_amount,omitzero"`
	Quantity     string `json:"quantity"`
	Amount       string `json:"amount"`
	Currency     string `json:"currency"`
	Calculation  string `json:"calculation"`
	Replaces     string `json:"replaces,omitzero"`
	CorrectsKind string `json:"corrects_kind,omitzero"`
	Corrects     string `json:"corrects,omitzero"`
	Lifetime     int    `json:"lifetime,omitzero"`
	Credit       bool   `json:"credit,omitzero"`
	Pinned       bool   `json:"pinned,omitzero"`
	Origin       string `json:"origin,omitzero"`
	Reference    string `json:"reference,omitzero"`
	Fingerprint  string `json:"fingerprint,omitzero"`
	Term         Term   `json:"term,omitzero"`
}

type Term struct {
	Start string `json:"start"`
	End   string `json:"end"`
}

type ApplicationView struct {
	Application      Application
	State            string
	Expiry           time.Time
	ReversedQuantity string
	ReversedAmount   string
	ReservedBy       string
	ReservedAt       time.Time
	ConfirmedBy      string
	ConfirmedAt      time.Time
	ReleasedBy       string
	ReleasedAt       time.Time
	ReplacedBy       string
	ReplacedAt       time.Time
	Digest           string
}

type Decision struct {
	Reason      string
	Application ApplicationView
}

type Reversal struct {
	ID          string `json:"id"`
	Application string `json:"application"`
	Quantity    string `json:"quantity"`
	Amount      string `json:"amount"`
}

type ReversalView struct {
	Reversal    Reversal
	State       string
	Author      string
	Approver    string
	CancelledBy string
	Digest      string
	WrittenAt   time.Time
	ApprovedAt  time.Time
	CancelledAt time.Time
}

type BatchRefusal struct {
	Index       int
	Application string
	Reason      string
}

type SourceView struct {
	Source       string
	Quantity     string
	Amount       string
	Currency     string
	Remaining    []Remaining
	UsedQuantity string
	UsedAmount   string
}

type Remaining struct {
	Application string
	Scope       Scope
	Quantity    string
	Amount      string
}

type Limits struct {
	Contracts    int
	Revisions    int
	Components   int
	Applications int
	Sources      int
	Reversals    int
	Batch        int
	Holds        int
	Dismissals   int
	Workspaces   int
}

type HoldView struct {
	ID           string
	Kind         string
	State        string
	Scope        Scope
	Start        string
	End          string
	Calculation  string
	Candidate    string
	Applications []string
	Reason       string
	Count        int
	FirstSeen    time.Time
	LastSeen     time.Time
	RecordedBy   string
	ResolvedBy   string
	ApprovedBy   string
	ApprovedAt   time.Time
}

type DismissalView struct {
	Source     string
	Other      string
	State      string
	Author     string
	Approver   string
	WrittenAt  time.Time
	ApprovedAt time.Time
}

func (l Limits) valid() bool {
	return l.Contracts > 0 && l.Contracts <= 100000 && l.Revisions > 0 && l.Revisions <= 1000 && l.Components > 0 && l.Components <= 1000 &&
		l.Applications > 0 && l.Applications <= 1000000 && l.Sources > 0 && l.Sources <= 1000000 && l.Reversals > 0 && l.Reversals <= 1000 &&
		l.Batch > 0 && l.Batch <= 10000 && l.Holds >= 0 && l.Holds <= 1000000 && l.Dismissals >= 0 && l.Dismissals <= 1000000 &&
		l.Workspaces >= 0 && l.Workspaces <= 1000000
}

func (l Limits) withDefaults() Limits {
	if l.Holds == 0 {
		l.Holds = defaultHolds
	}
	if l.Dismissals == 0 {
		l.Dismissals = defaultHolds
	}
	return l
}

func (l Limits) share(total int) int {
	if l.Workspaces == 0 {
		return total
	}
	return total / l.Workspaces
}

func validFingerprint(text string) bool {
	if len(text) != 64 {
		return false
	}
	for index := 0; index < len(text); index++ {
		if c := text[index]; !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
			return false
		}
	}
	return true
}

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

func optionalID(id string) bool { return id == "" || validID(id) }

func validCurrency(code string) bool {
	return len(code) == 3 && code[0] >= 'A' && code[0] <= 'Z' && code[1] >= 'A' && code[1] <= 'Z' && code[2] >= 'A' && code[2] <= 'Z'
}

func validDate(text string) bool {
	if len(text) != 10 || text < "2000-01-01" || text > "2099-12-31" {
		return false
	}
	parsed, err := time.Parse("2006-01-02", text)
	return err == nil && parsed.Format("2006-01-02") == text
}
