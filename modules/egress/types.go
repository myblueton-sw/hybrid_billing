package egress

import (
	"errors"
	"net/netip"
)

var (
	ErrInvalid  = errors.New("a request or an input is incomplete or malformed")
	ErrNotFound = errors.New("what the request names does not exist in this workspace")
	ErrConflict = errors.New("another fact is already recorded under this identifier")
	ErrRejected = errors.New("a recorded state or rule refuses this request")
	ErrLimit    = errors.New("a configured limit or bound is exceeded")
)

const (
	maxIDBytes      = 128
	maxURLBytes     = 2048
	maxWorkspaces   = 100000
	maxDestinations = 10000
	maxAllowlist    = 64

	KindHuman     = "human"
	KindAssistant = "assistant"
	KindSystem    = "system"

	StateProposed = "proposed"
	StateActive   = "active"
	StateStopped  = "stopped"
	StateRevoked  = "revoked"

	ReasonAINotAllowed       = "ai_not_allowed"
	ReasonNotHuman           = "not_human"
	ReasonSelfApproval       = "self_approval"
	ReasonNotPending         = "not_pending"
	ReasonNotActive          = "not_active"
	ReasonRevoked            = "revoked"
	ReasonPending            = "proposal_pending"
	ReasonRequesterLostRight = "requester_lost_right"
)

type Refusal struct {
	Reason string
}

func (e Refusal) Error() string { return ErrRejected.Error() + ": " + e.Reason }

func (e Refusal) Unwrap() error { return ErrRejected }

type Limits struct {
	Workspaces   int
	Destinations int
	Allowlist    int
}

type Actor struct {
	ID   string
	Kind string
}

type Destination struct {
	ID               string
	URL              string
	Host             string
	Port             uint16
	PrivateAllowlist []netip.Prefix
}

type View struct {
	Destination Destination
	State       string
	Pending     *Destination
	Proposer    string
	Approver    string
	Reason      string
}
