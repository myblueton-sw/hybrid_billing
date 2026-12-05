package shareuse

import (
	"errors"
	"fmt"
	"time"
)

var (
	ErrInvalid  = errors.New("the stated uses do not form one take")
	ErrNotFound = errors.New("the consumer holds no share use")
	ErrConflict = errors.New("the consumer already holds other uses or another proposal")
	ErrRejected = errors.New("the stored state or a rule does not allow this step")

	ErrShareInUse   = fmt.Errorf("%w: share_in_use", ErrRejected)
	ErrNotStranded  = fmt.Errorf("%w: invalid_stage", ErrRejected)
	ErrSelfApproval = fmt.Errorf("%w: self_approval", ErrRejected)
)

type Kind string

const (
	ChargeBasis Kind = "charge_basis"
	CostOfSale  Kind = "cost_of_sale"
	PoolBalance Kind = "pool_balance"
)

const (
	ConsumerEvent   = "consumer_event"
	ConsumerMissing = "consumer_missing"
)

func (k Kind) Known() bool {
	return k == ChargeBasis || k == CostOfSale || k == PoolBalance
}

type Consumer struct {
	Kind Kind   `json:"kind"`
	ID   string `json:"id"`
}

type Use struct {
	Pool     string
	Version  int
	Start    time.Time
	End      time.Time
	Target   string
	Consumer Consumer
	Sequence uint64
	Actor    string
	Taken    time.Time
}

type Stranded struct {
	ConsumerMissing bool `json:"consumer_missing"`
	ClaimsClear     bool `json:"claims_clear"`
}

type Release struct {
	Consumer Consumer
	Actor    string
	Proposer string
	Approver string
	Reason   string
	Uses     []Use
}

type Key struct {
	Pool       string
	Start, End int64
	Target     string
}

func KeyOf(use *Use) Key {
	return Key{use.Pool, use.Start.Unix(), use.End.Unix(), use.Target}
}
