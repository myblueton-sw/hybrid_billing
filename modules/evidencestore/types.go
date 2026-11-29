package evidencestore

import (
	"errors"

	"github.com/myblueton-sw/hybrid_billing/modules/evidence"
)

var (
	ErrInvalid        = errors.New("request is incomplete or malformed")
	ErrNotFound       = errors.New("object does not exist in this workspace")
	ErrConflict       = errors.New("request conflicts with what is stored")
	ErrRejected       = errors.New("the stored state does not allow this step")
	ErrLimit          = errors.New("a configured limit is exceeded")
	ErrCorrupted      = errors.New("object failed its integrity check")
	ErrKeyUnavailable = errors.New("the key that sealed this object is unavailable")
	ErrUnsafe         = errors.New("remote store path, type, owner or mode is unsafe")
)

const (
	Backend           = "memory"
	KeyResponsibility = "installation"
	MaxObject         = 64 << 20
	MaxSealsPerKey    = 1 << 32
	MinBudgetMiB      = 16
	MaxBudgetMiB      = 8192
	DefaultBudgetMiB  = 512
	maxIDBytes        = 128
	digestHex         = 64
	tagBytes          = 16
	nonceBytes        = 12
	keyBytes          = 32
)

type Config struct {
	BudgetMiB int
}

func (c Config) valid() bool {
	return c.BudgetMiB >= MinBudgetMiB && c.BudgetMiB <= MaxBudgetMiB
}

type Receipt struct {
	Location string
	KeyID    string
	Sealed   int64
	Receipt  string
}

type Ledger interface {
	ReportLoss(workspaceID, id string, kind evidence.CustodyKind, location string, reason evidence.LossReason) (evidence.Listed, error)
	ConsumeDeletion(workspaceID, id string, deletion evidence.DeletionToken) error
}

type Failure struct {
	Workspace string
	Artifact  string
	Location  string
	Reason    evidence.LossReason
}

type Sweep struct {
	Checked int
	Failed  []Failure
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

func validDigest(sum string) bool {
	if len(sum) != digestHex {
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
