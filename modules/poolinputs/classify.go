package poolinputs

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"math/big"
	"slices"
	"strings"

	"github.com/myblueton-sw/hybrid_billing/packages/primitives/decimal"
)

type claimed struct {
	line   string
	amount decimal.Decimal
	target string
}

type verdict struct {
	outside bool
	reason  string
	refused bool
	kind    Kind
	claim   claimed
}

func value(line Line, field string) (string, bool) {
	cell, found := line.Cells[field]
	if field == "" || !found || cell.Null {
		return "", false
	}
	return cell.Text, true
}

func (s Selector) matches(line Line) bool {
	text, found := value(line, s.Field)
	return s != Selector{} && found && text == s.Value
}

func claim(in Inputs, line Line) (Kind, string) {
	if text, found := value(line, in.Fields.Direct); found && in.Direct[text] != "" {
		return Direct, in.Direct[text]
	}
	if text, found := value(line, in.Fields.Tag); found && in.Tag[text] != "" {
		return Tag, in.Tag[text]
	}
	for _, rule := range []struct {
		kind     Kind
		selector Selector
	}{{Ratio, in.Ratio}, {Usage, in.Usage}, {Reservation, in.Reservation}} {
		if rule.selector.matches(line) {
			return rule.kind, ""
		}
	}
	return Common, ""
}

func judge(profile decimal.Profile, in Inputs, members map[Span][]Segment, line Line) (verdict, error) {
	span, from, until, readable := spanOf(in, line)
	if !readable {
		return verdict{reason: LineUnreadable}, nil
	}
	segments, known := members[span]
	if !known || !covers(segments, from, until) {
		return verdict{}, ErrInvalid
	}
	first, touches, crosses := segments[0].Pool, false, false
	for _, segment := range segments {
		touches = touches || segment.Pool == in.Pool
		crosses = crosses || segment.Pool != first
	}
	switch {
	case touches && crosses:
		return verdict{reason: MembershipSplit}, nil
	case first != in.Pool:
		return verdict{outside: true}, nil
	}
	currency, found := value(line, in.Fields.Currency)
	if !found {
		return verdict{reason: LineUnreadable}, nil
	}
	if currency != in.Currency {
		return verdict{reason: CurrencyMismatch, refused: true}, nil
	}
	text, found := value(line, in.Fields.Cost)
	if !found {
		return verdict{reason: CostMissing}, nil
	}
	amount, err := decimal.Parse(profile, text)
	switch {
	case err != nil:
		return verdict{reason: LineUnreadable}, nil
	case amount.Sign() < 0:
		return verdict{reason: CostNegative}, nil
	}
	kind, target := claim(in, line)
	return verdict{kind: kind, claim: claimed{line: line.ID, amount: amount, target: target}}, nil
}

func digest(kind Kind, lines []claimed) string {
	hash := sha256.New()
	write := func(text string) {
		var size [8]byte
		binary.BigEndian.PutUint64(size[:], uint64(len(text)))
		hash.Write(size[:])
		hash.Write([]byte(text))
	}
	write("poolinputs.lines.v1")
	write(string(kind))
	for _, line := range lines {
		write(line.line)
		write(line.amount.String())
	}
	return hex.EncodeToString(hash.Sum(nil))
}

func sum(profile decimal.Profile, values []decimal.Decimal) (decimal.Decimal, error) {
	total, err := decimal.Parse(profile, "0")
	for _, one := range values {
		if err != nil {
			break
		}
		total, err = decimal.Add(profile, total, one)
	}
	if err != nil {
		return decimal.Decimal{}, ErrLimit
	}
	return total, nil
}

func quantized(quantum decimal.Decimal, lines []claimed) bool {
	finest := 0
	for _, line := range lines {
		finest = max(finest, line.amount.Scale())
	}
	if quantum.Scale() < finest {
		return false
	}
	unit := new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(quantum.Scale()-finest)), nil)
	return new(big.Int).Rem(unit, quantum.Coefficient()).Sign() == 0
}

func perTarget(profile decimal.Profile, lines []claimed) ([]TargetAmount, error) {
	grouped := map[string][]decimal.Decimal{}
	for _, line := range lines {
		grouped[line.target] = append(grouped[line.target], line.amount)
	}
	var out []TargetAmount
	for target, amounts := range grouped {
		total, err := sum(profile, amounts)
		if err != nil {
			return nil, err
		}
		out = append(out, TargetAmount{Target: target, Amount: total.String()})
	}
	slices.SortFunc(out, func(a, b TargetAmount) int { return strings.Compare(a.Target, b.Target) })
	return out, nil
}

func Classify(profile decimal.Profile, in Inputs, batch Batch, limits Limits) (Result, error) {
	if !limits.valid() || !in.valid(limits.Map) || len(batch.Lines) > limits.Lines {
		return Result{}, ErrInvalid
	}
	quantum, err := decimal.Parse(profile, in.Quantum)
	if err != nil || quantum.Sign() <= 0 {
		return Result{}, ErrInvalid
	}
	var result Result
	steps := map[Kind][]claimed{}
	var all []claimed
	refused := false
	seen := map[string]bool{}
	for _, line := range batch.Lines {
		if !validID(line.ID) || seen[line.ID] {
			return Result{}, ErrInvalid
		}
		seen[line.ID] = true
		found, err := judge(profile, in, batch.Members, line)
		switch {
		case err != nil:
			return Result{}, err
		case found.outside:
			result.Outside++
		case found.reason != "":
			result.Findings = append(result.Findings, Finding{Line: line.ID, Reason: found.reason})
			refused = refused || found.refused
		default:
			steps[found.kind] = append(steps[found.kind], found.claim)
			all = append(all, found.claim)
		}
	}
	slices.SortFunc(result.Findings, func(a, b Finding) int {
		return strings.Compare(a.Reason+"\x00"+a.Line, b.Reason+"\x00"+b.Line)
	})
	switch {
	case refused:
		return result, ErrCurrencyMismatch
	case len(result.Findings) > 0:
		result.Held = true
		return result, nil
	case !quantized(quantum, all):
		return Result{}, ErrNotQuantized
	}
	var totals []decimal.Decimal
	for _, kind := range order {
		lines := steps[kind]
		slices.SortFunc(lines, func(a, b claimed) int { return strings.Compare(a.line, b.line) })
		amounts := make([]decimal.Decimal, len(lines))
		for index, line := range lines {
			amounts[index] = line.amount
		}
		total, err := sum(profile, amounts)
		if err != nil {
			return Result{}, err
		}
		if total.Sign() == 0 {
			delete(steps, kind)
			continue
		}
		totals = append(totals, total)
		result.Steps = append(result.Steps, StepAmount{Kind: kind, Amount: total.String(), Lines: len(lines), Digest: digest(kind, lines)})
	}
	amount, err := sum(profile, totals)
	if err != nil {
		return Result{}, err
	}
	result.Amount = amount.String()
	if in.Amount != "" {
		stated, err := decimal.Parse(profile, in.Amount)
		if err != nil || !stated.Equal(amount) {
			return Result{}, ErrStepsDoNotAddUp
		}
	}
	if result.Direct, err = perTarget(profile, steps[Direct]); err != nil {
		return Result{}, err
	}
	if result.Tag, err = perTarget(profile, steps[Tag]); err != nil {
		return Result{}, err
	}
	return result, nil
}
