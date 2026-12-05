package poolinputs

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/myblueton-sw/hybrid_billing/packages/primitives/decimal"
)

const (
	StatementMissing = "statement_missing"
	MemberUnmapped   = "member_unmapped"
	WeightNotKnown   = "weight_not_known"
)

var (
	ErrStatementMissing = errors.New(StatementMissing)
	ErrMemberUnmapped   = errors.New(MemberUnmapped)
)

type Measure string

const (
	CPUSeconds        Measure = "cpu_seconds"
	MemoryByteSeconds Measure = "memory_byte_seconds"
	DiskByteSeconds   Measure = "disk_byte_seconds"
)

type Target struct {
	ID    string
	From  time.Time
	Until time.Time
}

type Statement struct {
	Workspace         string
	Source            string
	ID                string
	Organization      string
	From              time.Time
	Until             time.Time
	CPUSeconds        string
	MemoryByteSeconds string
	DiskByteSeconds   string
}

type StatementSource interface {
	Statement(workspace, source, organization string, from, until time.Time) (Statement, error)
}

type Basis struct {
	From         time.Time
	Until        time.Time
	Targets      []Target
	Source       string
	Measure      Measure
	Ratios       map[string]string
	Reservations map[string]string
	Pinned       map[string]string
	Size         int
}

type Weight struct {
	Target string
	Weight string
}

type Chunk struct {
	Step     Kind
	Position int
	Weights  []Weight
	Source   string
}

type Declared struct {
	Step   Kind
	Chunks int
}

type Pin struct {
	Target    string
	Statement string
}

type WeightFinding struct {
	Step   Kind
	Target string
	Reason string
}

type Plan struct {
	Held       bool
	Findings   []WeightFinding
	Declared   []Declared
	Chunks     []Chunk
	Statements []Pin
}

type sourced struct {
	weight Weight
	origin string
}

func (m Measure) of(statement Statement) (string, bool) {
	switch m {
	case CPUSeconds:
		return statement.CPUSeconds, true
	case MemoryByteSeconds:
		return statement.MemoryByteSeconds, true
	case DiskByteSeconds:
		return statement.DiskByteSeconds, true
	}
	return "", false
}

func (b Basis) valid(in Inputs, limits Limits) (map[string]Target, bool) {
	if !b.From.Before(b.Until) || b.Size < 1 || len(b.Targets) > limits.Map {
		return nil, false
	}
	targets := map[string]Target{}
	for _, target := range b.Targets {
		if _, twice := targets[target.ID]; twice || !validID(target.ID) || !target.From.Before(target.Until) {
			return nil, false
		}
		targets[target.ID] = target
	}
	for _, mapped := range []map[string]string{in.Direct, in.Tag} {
		for _, target := range mapped {
			if _, known := targets[target]; !known {
				return nil, false
			}
		}
	}
	for _, keyed := range []map[string]string{b.Ratios, b.Reservations, b.Pinned} {
		for target := range keyed {
			if _, known := targets[target]; !known {
				return nil, false
			}
		}
	}
	for _, statement := range b.Pinned {
		if !validID(statement) {
			return nil, false
		}
	}
	return targets, true
}

func active(target Target, from, until time.Time) (time.Time, time.Time, bool) {
	start, end := target.From, target.Until
	if start.Before(from) {
		start = from
	}
	if end.After(until) {
		end = until
	}
	return start, end, start.Before(end)
}

func chunkDigest(kind Kind, lines string, weights []sourced) string {
	hash := sha256.New()
	write := func(text string) {
		var size [8]byte
		binary.BigEndian.PutUint64(size[:], uint64(len(text)))
		hash.Write(size[:])
		hash.Write([]byte(text))
	}
	write("poolinputs.chunk.v1")
	write(string(kind))
	write(lines)
	for _, one := range weights {
		write(one.weight.Target)
		write(one.weight.Weight)
		write(one.origin)
	}
	return hex.EncodeToString(hash.Sum(nil))
}

func exact(profile decimal.Profile, text string) (string, bool) {
	value, err := decimal.Parse(profile, text)
	if err != nil || value.Sign() < 0 {
		return "", false
	}
	return value.String(), true
}

func Weights(profile decimal.Profile, workspace string, in Inputs, basis Basis, result Result, statements StatementSource, limits Limits) (Plan, error) {
	if !validID(workspace) || !limits.valid() || !in.valid(limits.Map) || result.Held || absent(statements) || !profile.Valid() {
		return Plan{}, ErrInvalid
	}
	targets, formed := basis.valid(in, limits)
	if !formed {
		return Plan{}, ErrInvalid
	}
	ordered := make([]Target, 0, len(targets))
	for _, target := range targets {
		ordered = append(ordered, target)
	}
	slices.SortFunc(ordered, func(a, b Target) int { return strings.Compare(a.ID, b.ID) })
	var plan Plan
	var pins []Pin
	steps := map[Kind][]sourced{}
	hold := func(kind Kind, target, reason string) {
		plan.Findings = append(plan.Findings, WeightFinding{Step: kind, Target: target, Reason: reason})
	}
	for _, step := range result.Steps {
		switch step.Kind {
		case Direct, Tag:
			sums := result.Direct
			if step.Kind == Tag {
				sums = result.Tag
			}
			for _, one := range sums {
				target, known := targets[one.Target]
				if _, _, inside := active(target, basis.From, basis.Until); !known || !inside {
					return Plan{}, ErrInvalid
				}
				steps[step.Kind] = append(steps[step.Kind], sourced{weight: Weight{Target: one.Target, Weight: one.Amount}, origin: "lines"})
			}
		case Ratio, Reservation:
			stated := basis.Ratios
			if step.Kind == Reservation {
				stated = basis.Reservations
			}
			for _, target := range ordered {
				if _, _, inside := active(target, basis.From, basis.Until); !inside {
					continue
				}
				text, found := stated[target.ID]
				value, known := exact(profile, text)
				if !found || !known {
					hold(step.Kind, target.ID, WeightNotKnown)
					continue
				}
				steps[step.Kind] = append(steps[step.Kind], sourced{weight: Weight{Target: target.ID, Weight: value}, origin: "stated"})
			}
		case Usage:
			if _, named := basis.Measure.of(Statement{}); !named || !validID(basis.Source) {
				return Plan{}, ErrInvalid
			}
			for _, target := range ordered {
				from, until, inside := active(target, basis.From, basis.Until)
				if !inside {
					continue
				}
				statement, err := statements.Statement(workspace, basis.Source, target.ID, from, until)
				switch {
				case errors.Is(err, ErrStatementMissing):
					hold(Usage, target.ID, StatementMissing)
					continue
				case errors.Is(err, ErrMemberUnmapped):
					hold(Usage, target.ID, MemberUnmapped)
					continue
				case err != nil:
					return Plan{}, ErrPort
				case statement.Workspace != workspace || statement.Source != basis.Source || statement.Organization != target.ID ||
					!statement.From.Equal(from) || !statement.Until.Equal(until) || !validID(statement.ID):
					return Plan{}, ErrPort
				case basis.Pinned != nil && basis.Pinned[target.ID] != statement.ID:
					return Plan{}, ErrEvidenceStale
				}
				text, _ := basis.Measure.of(statement)
				value, known := exact(profile, text)
				if !known {
					hold(Usage, target.ID, WeightNotKnown)
					continue
				}
				pins = append(pins, Pin{Target: target.ID, Statement: statement.ID})
				steps[Usage] = append(steps[Usage], sourced{weight: Weight{Target: target.ID, Weight: value}, origin: statement.ID + "/" + string(basis.Measure) + "/" + from.UTC().Format(time.RFC3339Nano) + "/" + until.UTC().Format(time.RFC3339Nano)})
			}
		}
	}
	if len(plan.Findings) > 0 {
		plan.Held = true
		return plan, nil
	}
	for _, step := range result.Steps {
		weights := steps[step.Kind]
		count := 0
		for start := 0; start < len(weights); start += basis.Size {
			part := weights[start:min(start+basis.Size, len(weights))]
			count++
			chunk := Chunk{Step: step.Kind, Position: count, Source: chunkDigest(step.Kind, step.Digest, part)}
			for _, one := range part {
				chunk.Weights = append(chunk.Weights, one.weight)
			}
			plan.Chunks = append(plan.Chunks, chunk)
		}
		plan.Declared = append(plan.Declared, Declared{Step: step.Kind, Chunks: count})
	}
	plan.Statements = pins
	return plan, nil
}
