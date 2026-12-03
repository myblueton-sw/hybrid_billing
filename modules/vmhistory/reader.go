package vmhistory

import (
	"context"
	"errors"
	"fmt"
	"time"
)

var (
	ErrReadThrottled  = errors.New("the source asks the reader to wait")
	ErrReadAccessLost = errors.New("the source no longer grants read access")
	ErrWindowExpired  = fmt.Errorf("%w: window_expired", ErrRejected)
	ErrWindowOpen     = fmt.Errorf("%w: window_not_ended", ErrRejected)
)

type Stream string

const (
	StreamInventory Stream = "inventory"
	StreamEvents    Stream = "events"
	StreamSamples   Stream = "samples"
)

const (
	MinReadLimit = 1
	MaxReadLimit = 1000
)

type ReadWindow struct {
	Source string
	From   time.Time
	To     time.Time
	Cursor string
	Limit  int
}

type SourceAsset struct {
	ID           string    `json:"id"`
	Kind         AssetKind `json:"kind"`
	InstanceUUID string    `json:"instance_uuid"`
	Host         string    `json:"host,omitempty"`
	CPUs         string    `json:"cpus"`
	Memory       Size      `json:"memory"`
	Disk         Size      `json:"disk,omitzero"`
	Organization string    `json:"organization,omitempty"`
	PowerState   string    `json:"power_state"`
	BootTime     time.Time `json:"boot_time,omitzero"`
	Created      time.Time `json:"created"`
}

type SourceEvent struct {
	Key      int64     `json:"key"`
	At       time.Time `json:"at"`
	Type     string    `json:"type"`
	Asset    string    `json:"asset"`
	Host     string    `json:"host,omitempty"`
	FromHost string    `json:"from_host,omitempty"`
	CPUs     string    `json:"cpus,omitempty"`
	Memory   Size      `json:"memory,omitzero"`
	BootTime time.Time `json:"boot_time,omitzero"`
}

type SourceSample struct {
	Asset    string    `json:"asset"`
	Counter  string    `json:"counter"`
	Unit     string    `json:"unit"`
	Instance string    `json:"instance,omitempty"`
	Interval int64     `json:"interval"`
	At       time.Time `json:"at"`
	Value    string    `json:"value"`
}

type InventoryPage struct {
	Assets []SourceAsset
	Next   string
	Raw    []byte
}

type EventPage struct {
	Events []SourceEvent
	Next   string
	Raw    []byte
}

type SamplePage struct {
	Samples []SourceSample
	Next    string
	Raw     []byte
}

type Reader interface {
	Inventory(ctx context.Context, window ReadWindow) (InventoryPage, error)
	Events(ctx context.Context, window ReadWindow) (EventPage, error)
	Samples(ctx context.Context, window ReadWindow) (SamplePage, error)
}

type ReadThrottle struct {
	Wait time.Duration
}

func (e ReadThrottle) Error() string { return ErrReadThrottled.Error() + ": " + e.Wait.String() }

func (e ReadThrottle) Unwrap() error { return ErrReadThrottled }
