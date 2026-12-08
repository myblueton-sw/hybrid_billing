package server

import (
	"strings"

	"github.com/myblueton-sw/hybrid_billing/modules/intake"
	"github.com/myblueton-sw/hybrid_billing/modules/normalize"
	"github.com/myblueton-sw/hybrid_billing/modules/sourcefile"
)

func mappedColumns(view normalize.RevisionView) map[string]bool {
	out := map[string]bool{}
	for _, entry := range view.Entries {
		if entry.Source != "" {
			out[entry.Source] = true
		}
	}
	return out
}

func ignoredColumns(view normalize.RevisionView) map[string]bool {
	out := map[string]bool{}
	for _, name := range view.Ignored {
		out[name] = true
	}
	return out
}

func (p *normalizedCharges) ignorable(sourceVersion, text string) ([]string, bool) {
	if text == "" {
		return nil, true
	}
	known := p.ignorableColumns(sourceVersion)
	names := strings.Split(text, ",")
	for index, name := range names {
		if !known[name] || index > 0 && names[index-1] >= name {
			return nil, false
		}
	}
	return names, true
}

func evaluationOf(result sourcefile.Result) []string {
	if result.Unscanned && result.Scan == intake.NotRun {
		return []string{intake.EvaluationUnscanned}
	}
	return nil
}

func sampleLabel(name string) bool {
	return strings.HasPrefix(name, "sample-") || strings.HasPrefix(name, "synthetic-")
}

func (s *Server) labelsFitSeed(at intake.Subject) bool {
	if s.cfg.Seed == SeedSample {
		return sampleLabel(at.Provider)
	}
	return !sampleLabel(at.Provider) && !sampleLabel(at.Scope)
}

func evaluationBody(values []string) []string {
	return append([]string{}, values...)
}
