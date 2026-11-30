package sourcefile

import (
	"io"
	"sync"
	"time"
)

type Checker struct {
	limits   Limits
	scanner  Scanner
	clock    func() time.Time
	slots    chan struct{}
	mu       sync.Mutex
	refusals map[string][]Refusal
}

func New(limits Limits, scanner Scanner, clock func() time.Time) (*Checker, error) {
	if !limits.valid() || clock == nil {
		return nil, ErrInvalid
	}
	return &Checker{limits: limits, scanner: scanner, clock: clock, slots: make(chan struct{}, limits.Concurrent), refusals: map[string][]Refusal{}}, nil
}

func (c *Checker) Scanning() bool { return c != nil && c.scanner != nil }

type Held struct {
	owner  *Checker
	buffer *scratch
	result Result
	rows   []Row
	once   sync.Once
}

func (h *Held) Rows() []Row {
	out := make([]Row, len(h.rows))
	for index, row := range h.rows {
		cells := make(map[string]Cell, len(row.Cells))
		for name, cell := range row.Cells {
			cells[name] = cell
		}
		out[index] = Row{Locator: row.Locator, Key: row.Key, Cells: cells}
	}
	return out
}

func (h *Held) Result() Result { return h.result }

func (h *Held) Wipe() {
	h.once.Do(func() {
		h.buffer.wipe()
		h.rows = nil
		<-h.owner.slots
	})
}

func (h *Held) Commit(keep func(body []byte) (string, error)) error {
	defer h.Wipe()
	if keep == nil {
		return ErrInvalid
	}
	body, err := h.buffer.bytes()
	if err != nil {
		return err
	}
	defer clear(body)
	kept, err := keep(body)
	if err != nil {
		return err
	}
	if kept != h.result.Digest {
		return ErrDigest
	}
	return nil
}

func (c *Checker) Check(r io.Reader, expect Expect) (*Held, error) {
	if c == nil || r == nil || expect.WorkspaceID == "" || expect.Allow == nil || expect.Layout != Records && expect.Layout != Cells {
		return nil, ErrInvalid
	}
	select {
	case c.slots <- struct{}{}:
	default:
		return nil, ErrBusy
	}
	var held *scratch
	kept := false
	defer func() {
		if !kept {
			if held != nil {
				held.wipe()
			}
			<-c.slots
		}
	}()
	held, err := newScratch(c.limits.MaxSize)
	if err != nil {
		return nil, err
	}
	out := &Held{owner: c, buffer: held}
	digest, size, over, err := streamInto(held, r, c.limits.MaxSize)
	if err != nil {
		return nil, err
	}
	run := &check{limits: c.limits, expect: expect, reasons: map[string]bool{}, scanner: c.scanner, cap: min(c.limits.MaxExpanded, size*c.limits.MaxRatio)}
	format := Unknown
	if over {
		run.reason(TooLarge)
	} else if format, err = expanded(held, run); err != nil {
		return nil, err
	}
	out.result = run.result(digest, size, format)
	out.rows, run.rows = run.rows, nil
	if out.result.Passed() {
		kept = true
		return out, nil
	}
	c.refuse(expect.WorkspaceID, out.result)
	return nil, &RefusedError{Result: out.result}
}

func (c *Checker) refuse(workspace string, result Result) {
	now := c.clock()
	c.mu.Lock()
	defer c.mu.Unlock()
	held := c.refusals[workspace]
	kept := held[:0]
	for _, refusal := range held {
		if now.Sub(refusal.At) < c.limits.RefusalKeep {
			kept = append(kept, refusal)
		}
	}
	if len(kept) >= c.limits.Refusals {
		kept = append(kept[:0], kept[1:]...)
	}
	c.refusals[workspace] = append(kept, Refusal{Digest: result.Digest, Size: result.Size, Format: result.Format, Reasons: append([]string(nil), result.Reasons...), At: now})
}

func (c *Checker) Refusals(workspace string) []Refusal {
	if c == nil {
		return nil
	}
	now := c.clock()
	c.mu.Lock()
	defer c.mu.Unlock()
	var out []Refusal
	for _, refusal := range c.refusals[workspace] {
		if now.Sub(refusal.At) < c.limits.RefusalKeep {
			copied := refusal
			copied.Reasons = append([]string(nil), refusal.Reasons...)
			out = append(out, copied)
		}
	}
	return out
}
