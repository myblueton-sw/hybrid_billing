package evidence

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"time"
)

type GapRule string

const (
	BindGaps   GapRule = "bind"
	RefuseGaps GapRule = "refuse"
)

type CopyRule string

const (
	CopyOnHold   CopyRule = "copy"
	ReportOnHold CopyRule = "report"
)

type Config struct {
	Required []Kind
	OpenGaps GapRule
	HoldCopy CopyRule
	Held     func(RetentionRef) (bool, error)
}

func DefaultConfig() Config {
	return Config{Required: append([]Kind(nil), required...), OpenGaps: BindGaps, HoldCopy: CopyOnHold}
}

func (c Config) clean() (Config, bool) {
	if len(c.Required) == 0 || (c.OpenGaps != BindGaps && c.OpenGaps != RefuseGaps) || (c.HoldCopy != CopyOnHold && c.HoldCopy != ReportOnHold) {
		return Config{}, false
	}
	seen := map[Kind]bool{}
	for _, kind := range c.Required {
		if kind.rank() < 0 || seen[kind] {
			return Config{}, false
		}
		seen[kind] = true
	}
	c.Required = append([]Kind(nil), c.Required...)
	return c, true
}

type Rules struct {
	Required []Kind
	OpenGaps GapRule
}

type Scope struct {
	Customer string
	Period   string
}

func (s Scope) set() bool { return s.Customer != "" || s.Period != "" }

func (s Scope) key() string { return join(s.Customer, s.Period) }

type CorrectionReason string

const (
	WrongItems       CorrectionReason = "wrong_items"
	WrongSubject     CorrectionReason = "wrong_subject"
	Recalculated     CorrectionReason = "recalculated"
	ConfirmedInError CorrectionReason = "confirmed_in_error"
)

func (r CorrectionReason) known() bool {
	return r == WrongItems || r == WrongSubject || r == Recalculated || r == ConfirmedInError
}

type Approval struct {
	Proposer string
	Approver string
}

func (a Approval) valid() bool { return validID(a.Proposer) && validID(a.Approver) }

const (
	CurrentExists        = "current_exists"
	SupersedeUnknown     = "supersede_unknown"
	SupersedeOtherTarget = "supersede_other_target"
	SupersedePurged      = "supersede_purged"
	SupersedeNotCurrent  = "supersede_not_current"
	OpenGap              = "open_gap"
)

const (
	SelfApproval   = "self_approval"
	UnderHold      = "held"
	HoldUnknown    = "hold_unknown"
	BundlePurged   = "purged"
	NotCorrectable = "not_correctable"
	ImpactChanged  = "impact_changed"
	NothingCovered = "nothing_covered"
)

type Refusal struct {
	Code string
}

func (r Refusal) Error() string { return ErrRejected.Error() + ": " + r.Code }

func (r Refusal) Unwrap() error { return ErrRejected }

func refuse(code string) error { return Refusal{Code: code} }

type Correction struct {
	Old    string
	New    string
	Reason CorrectionReason
	At     time.Time
}

type ShortenImpact struct {
	AsOf     time.Time
	Bundle   string
	Retained time.Time
	Until    time.Time
	Items    int
	Digest   string
}

type Shortening struct {
	By     Approval
	At     time.Time
	Before time.Time
}

const (
	ExternalNone    = "none"
	ExternalHeld    = "held"
	ExternalUnknown = "unknown"
)

const (
	RetentionSource = "source"
	RetentionFinal  = "final"
)

type RetentionRef struct {
	ID     string
	Tenant string
	Class  string
}

func RetentionArtifact(workspaceID, artifactID string, kind Kind) RetentionRef {
	sum := sha256.Sum256([]byte(join("hb_evidence_retention_v1", workspaceID, artifactID)))
	class := RetentionFinal
	if strings.HasPrefix(string(kind), "source_") {
		class = RetentionSource
	}
	return RetentionRef{ID: "evidence:" + hex.EncodeToString(sum[:]), Tenant: workspaceID, Class: class}
}

type ExternalHold struct {
	ID        string
	Released  bool
	Artifacts []string
	Tenants   []string
	Classes   []string
}

func has(list []string, value string) bool {
	for _, known := range list {
		if known == value {
			return true
		}
	}
	return false
}

func (h ExternalHold) Covers(ref RetentionRef) bool {
	if h.Released || ref.ID == "" || ref.Tenant == "" {
		return false
	}
	if has(h.Artifacts, ref.ID) {
		return true
	}
	return has(h.Tenants, ref.Tenant) && (len(h.Classes) == 0 || has(h.Classes, ref.Class))
}

func Covering(ref RetentionRef, holds []ExternalHold) []string {
	var out []string
	for _, h := range holds {
		if h.Covers(ref) {
			out = append(out, h.ID)
		}
	}
	return out
}
