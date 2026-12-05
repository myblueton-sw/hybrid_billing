package commitment

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"hash"
	"strconv"

	"github.com/myblueton-sw/hybrid_billing/packages/primitives/decimal"
)

type Period struct {
	made       bool
	profile    decimal.Profile
	limits     Limits
	commitment Commitment
	month      string
	revision   int
	versions   []VersionStamp
	recovered  []string
	allRecover bool
	facts      Facts
	digest     string
}

type PeriodView struct {
	Commitment Commitment
	Month      string
	Revision   int
	Versions   []VersionStamp
	Facts      Facts
	Digest     string
}

func (p Period) View() PeriodView {
	facts := copyFacts(p.facts)
	return PeriodView{Commitment: p.commitment, Month: p.month, Revision: p.revision, Versions: append([]VersionStamp{}, p.versions...), Facts: facts, Digest: p.digest}
}

type printer struct{ sum hash.Hash }

func newPrinter(label string) printer {
	p := printer{sum: sha256.New()}
	p.field(label)
	return p
}

func (p printer) field(text string) {
	var size [8]byte
	binary.BigEndian.PutUint64(size[:], uint64(len(text)))
	p.sum.Write(size[:])
	p.sum.Write([]byte(text))
}

func (p printer) number(value int) { p.field(strconv.Itoa(value)) }

func (p printer) fields(texts ...string) {
	for _, text := range texts {
		p.field(text)
	}
}

func (p printer) hex() string { return hex.EncodeToString(p.sum.Sum(nil)) }

func (p printer) commitment(c Commitment) {
	p.fields(c.ID, c.Provider, c.PayerAccount, c.Kind, c.Currency, c.First, c.Last, c.Payment, c.Prepaid, c.Quantum, c.Recovery)
}

func periodDigest(workspace string, c Commitment, month string, number int, facts Facts, versions []VersionStamp) string {
	v2 := !onlyFirst(versions) || facts.extended()
	label := periodLabel
	if v2 {
		label = periodLabelV2
	}
	p := newPrinter(label)
	p.field(workspace)
	p.commitment(c)
	p.field(month)
	p.number(number)
	p.fields(facts.Recurring, facts.Amortized)
	p.number(len(facts.Lines))
	for _, line := range facts.Lines {
		p.fields(line.Source, line.Kind, line.Commitment, line.Account, line.Recurring, line.Amortized, line.List)
	}
	if v2 {
		p.number(len(versions))
		for _, stamp := range versions {
			p.number(stamp.Number)
			p.field(stamp.Digest)
		}
		p.fields(facts.Source.CountKey, facts.Source.Run, facts.Source.Manifest)
		p.number(len(facts.Lines))
		for _, line := range facts.Lines {
			p.field(line.Usage)
		}
		p.number(len(facts.Adjustments))
		for _, a := range facts.Adjustments {
			p.fields(a.Source, a.Kind, a.Part, a.Amount, a.Line, a.Counterpart)
		}
		if facts.Remaining == "" {
			p.fields(NotProvidedBySource, "")
		} else {
			p.fields(StatedProvided, facts.Remaining)
		}
	}
	return p.hex()
}
