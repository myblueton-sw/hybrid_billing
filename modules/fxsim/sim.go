package fxsim

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/fx"
)

const (
	FaultTimeout      = "timeout"
	FaultUnavailable  = "unavailable"
	FaultRefused      = "refused"
	FaultMalformed    = "malformed"
	FaultZero         = "zero"
	FaultNegative     = "negative"
	FaultWrongUnit    = "wrong_unit"
	FaultWrongPair    = "wrong_pair"
	FaultNotPublished = "not_published"
	FaultChanged      = "changed"

	maxFaults = 1000
	maxCalls  = 1000
)

var kinds = map[string]bool{FaultTimeout: true, FaultUnavailable: true, FaultRefused: true, FaultMalformed: true, FaultZero: true, FaultNegative: true,
	FaultWrongUnit: true, FaultWrongPair: true, FaultNotPublished: true, FaultChanged: true}

type Fault struct {
	Base  string
	Quote string
	Date  string
	Kind  string
	Calls int
	Value string
}

type FaultPlan struct {
	Faults []Fault
}

type Simulator struct {
	mu      sync.Mutex
	fixture *fixture
	faults  map[[3]string]Fault
	counts  map[[3]string]int
	calls   int
}

var _ fx.Provider = (*Simulator)(nil)

func code(text string) bool {
	return len(text) == 3 && text[0] >= 'A' && text[0] <= 'Z' && text[1] >= 'A' && text[1] <= 'Z' && text[2] >= 'A' && text[2] <= 'Z'
}

func date(text string) bool {
	day, err := time.Parse(time.DateOnly, text)
	return err == nil && day.Format(time.DateOnly) == text
}

func positiveCanonical(text string) bool {
	whole, fraction, dotted := text, "", false
	for index := 0; index < len(text); index++ {
		if text[index] == '.' {
			whole, fraction, dotted = text[:index], text[index+1:], true
			break
		}
	}
	digits := func(part string) bool {
		for index := 0; index < len(part); index++ {
			if part[index] < '0' || part[index] > '9' {
				return false
			}
		}
		return part != ""
	}
	if len(text) > 64 || !digits(whole) || (len(whole) > 1 && whole[0] == '0') || (dotted && (!digits(fraction) || fraction[len(fraction)-1] == '0')) {
		return false
	}
	return whole != "0" || dotted
}

func (p FaultPlan) index() (map[[3]string]Fault, bool) {
	if len(p.Faults) > maxFaults {
		return nil, false
	}
	out := map[[3]string]Fault{}
	for _, f := range p.Faults {
		at := [3]string{f.Base, f.Quote, f.Date}
		changed := f.Kind == FaultChanged
		if !code(f.Base) || !code(f.Quote) || f.Base == f.Quote || !date(f.Date) || !kinds[f.Kind] || f.Calls < 0 || f.Calls > maxCalls ||
			changed != (f.Value != "") || (changed && (f.Calls != 0 || !positiveCanonical(f.Value))) {
			return nil, false
		}
		if _, twice := out[at]; twice {
			return nil, false
		}
		out[at] = f
	}
	return out, true
}

func New(plan FaultPlan) (*Simulator, error) {
	faults, ok := plan.index()
	if !ok {
		return nil, fx.ErrInvalid
	}
	return &Simulator{fixture: loaded(), faults: faults, counts: map[[3]string]int{}}, nil
}

func (s *Simulator) Fetch(ctx context.Context, request fx.FetchRequest) (fx.FetchResponse, error) {
	if err := ctx.Err(); err != nil {
		return fx.FetchResponse{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.calls++
	if request.Source != Source || request.Series != Series || !known(request.Base, request.Quote) || !date(request.Date) || request.Date < firstDay || request.Date > lastDay {
		return fx.FetchResponse{}, fmt.Errorf("fxsim does not serve %s %s %s/%s: %w", request.Source, request.Series, request.Base, request.Quote, fx.ErrRefused)
	}
	at := [3]string{request.Base, request.Quote, request.Date}
	s.counts[at]++
	response := fx.FetchResponse{Source: Source, Series: Series, Base: request.Base, Quote: request.Quote, Date: request.Date}
	stored, published := s.fixture.rates[at]
	if published {
		response.Published, response.Unit, response.Value = true, stored.unit, stored.value
	}
	f, faulted := s.faults[at]
	if !faulted || (f.Calls > 0 && s.counts[at] > f.Calls) {
		return response, nil
	}
	return s.inject(f, response, s.counts[at])
}

func (s *Simulator) inject(f Fault, response fx.FetchResponse, count int) (fx.FetchResponse, error) {
	if !response.Published && f.Kind != FaultTimeout && f.Kind != FaultUnavailable && f.Kind != FaultRefused && f.Kind != FaultMalformed && f.Kind != FaultWrongPair {
		return response, nil
	}
	switch f.Kind {
	case FaultTimeout:
		return fx.FetchResponse{}, fmt.Errorf("fxsim call %d for %s ran out of time: %w", count, f.Date, context.DeadlineExceeded)
	case FaultUnavailable:
		return fx.FetchResponse{}, fmt.Errorf("fxsim call %d for %s found the service down: %w", count, f.Date, fx.ErrUnavailable)
	case FaultRefused:
		return fx.FetchResponse{}, fmt.Errorf("fxsim call %d for %s was refused: %w", count, f.Date, fx.ErrRefused)
	case FaultMalformed:
		response.Series = "close price"
	case FaultZero:
		response.Value = "0"
	case FaultNegative:
		response.Value = "-" + response.Value
	case FaultWrongUnit:
		response.Unit = 7
	case FaultWrongPair:
		response.Base, response.Quote = response.Quote, response.Base
	case FaultNotPublished:
		response.Published, response.Unit, response.Value = false, 0, ""
	case FaultChanged:
		if count > 1 {
			response.Value = f.Value
		}
	}
	return response, nil
}

func (s *Simulator) Calls() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.calls
}
