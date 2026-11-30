package connectors

import (
	"context"
	"errors"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/sourceenvelope"
)

var (
	ErrThrottled  = errors.New("the source asks the collector to wait")
	ErrAccessLost = errors.New("the source no longer grants access")
	ErrMoved      = errors.New("the source reports a newer revision")
	ErrPartGone   = errors.New("the source lists a part it does not deliver")
)

type Target struct {
	Workspace     string
	Connection    string
	Provider      string
	SourceAccount string
	ScopeID       string
	Operation     Operation
	Kind          Kind
	PeriodStart   time.Time
	PeriodEnd     time.Time
}

type Scope struct {
	ID     string
	Parent string
	From   time.Time
	To     time.Time
}

type Listing struct {
	Revision uint64
	Shape    Shape
	Origin   Origin
	Parts    []Part
	Cursor   string
	Pages    int
	Rows     int64
}

type Fetch struct {
	Target Target
	Part   string
	Cursor string
}

type Line struct {
	Envelope sourceenvelope.Envelope
	Member   string
}

type Batch struct {
	Revision uint64
	Part     Part
	Cursor   string
	Next     string
	Rows     int64
	Checksum string
	Lines    []Line
}

type Adapter interface {
	Discover(ctx context.Context, target Target) ([]Scope, error)
	ValidateConnection(ctx context.Context, target Target) error
	FetchCosts(ctx context.Context, fetch Fetch) (Batch, error)
	FetchInvoices(ctx context.Context, fetch Fetch) (Batch, error)
	Checkpoint(ctx context.Context, target Target) (Listing, error)
}

type Throttle struct {
	Wait time.Duration
}

func (e Throttle) Error() string { return ErrThrottled.Error() + ": " + e.Wait.String() }

func (e Throttle) Unwrap() error { return ErrThrottled }

type AccessLoss struct {
	Reason LossReason
}

func (e AccessLoss) Error() string { return ErrAccessLost.Error() + ": " + string(e.Reason) }

func (e AccessLoss) Unwrap() error { return ErrAccessLost }

type Moved struct {
	Revision uint64
}

func (e Moved) Error() string { return ErrMoved.Error() }

func (e Moved) Unwrap() error { return ErrMoved }

func EnvelopeSource(provider, account string) string { return provider + ":" + account }
