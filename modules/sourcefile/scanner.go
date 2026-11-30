package sourcefile

import "bytes"

type Verdict string

const (
	Clean    Verdict = "clean"
	Infected Verdict = "infected"
)

type Scanner interface {
	Name() string
	Scan(data []byte) (Verdict, error)
}

const SyntheticSignature = "HB-SYNTHETIC-ANTIVIRUS-TEST-SIGNATURE"

type Synthetic struct{}

func (Synthetic) Name() string { return "synthetic" }

func (Synthetic) Scan(data []byte) (Verdict, error) {
	if bytes.Contains(data, []byte(SyntheticSignature)) {
		return Infected, nil
	}
	return Clean, nil
}
