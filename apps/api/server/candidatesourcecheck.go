package server

import (
	"bytes"
	"errors"
	"fmt"
	"log/slog"
	"strings"

	"github.com/myblueton-sw/hybrid_billing/modules/evidencelink"
	"github.com/myblueton-sw/hybrid_billing/modules/intake"
	"github.com/myblueton-sw/hybrid_billing/modules/sourcefile"
)

type sourceRefusal struct {
	Reasons []string
	Fields  []string
}

func (e sourceRefusal) Error() string {
	return fmt.Sprintf("%s: source file refused: %s", errCandidateInvalid, strings.Join(e.Reasons, ","))
}

func (e sourceRefusal) Unwrap() error { return errCandidateInvalid }

func (p *normalizedCharges) checkSource(spec intake.Spec, prepared sourcePrepared, index int) (intake.Spec, error) {
	allow := func(field string) bool { return prepared.allow[field] }
	cost, currency := prepared.packet.CostField, prepared.packet.CurrencyField
	held, err := p.files.Check(bytes.NewReader(prepared.bodies[index]), sourcefile.Expect{WorkspaceID: spec.Subject.WorkspaceID, Layout: sourcefile.Cells, Allow: allow,
		Required: []string{cost, currency}, Amount: cost, Currency: currency, Profile: p.sourceProfile})
	var refused *sourcefile.RefusedError
	switch {
	case errors.As(err, &refused):
		result := refused.Result
		p.log().Warn("source_file_refused", "workspace", spec.Subject.WorkspaceID, "artifact", spec.ID, "format", string(result.Format), "size", result.Size,
			"digest", result.Digest, "reasons", result.Reasons, "field_count", len(result.Fields), "field_hashes", fieldHashes(result.Fields))
		return spec, sourceRefusal{Reasons: result.Reasons, Fields: result.Fields}
	case errors.Is(err, sourcefile.ErrBusy):
		return spec, fmt.Errorf("%w: %w", errCandidateLimit, err)
	case err != nil:
		return spec, err
	}
	result := held.Result()
	if result.Digest != spec.Bytes || result.Size != spec.Size || result.Expanded != spec.Expanded || !locateRows(held.Rows(), prepared, index) {
		held.Wipe()
		return spec, errCandidateInvalid
	}
	spec.Scan, spec.Syntax, spec.Bodies = result.Scan, result.Syntax, result.Bodies
	keep := func(body []byte) (string, error) { return evidencelink.Digest(body), nil }
	if p.keeper != nil {
		keep = func(body []byte) (string, error) { return p.keeper.keepSource(spec, body) }
	}
	if err := held.Commit(keep); err != nil {
		return spec, err
	}
	return spec, nil
}

func locateRows(parsed []sourcefile.Row, prepared sourcePrepared, index int) bool {
	rows, records := prepared.packet.Artifacts[index].Rows, prepared.records[index]
	if len(parsed) != len(rows) || len(records) != len(rows) {
		return false
	}
	for at, row := range rows {
		read := parsed[at]
		if read.Key != row.Key.Key || records[at].Key != row.Key.Key || len(read.Cells) != len(row.Cells) {
			return false
		}
		for name, cell := range row.Cells {
			if got, found := read.Cells[name]; !found || got.Text != cell.Text || got.Null != cell.Null {
				return false
			}
		}
	}
	for at := range records {
		records[at].Locator = parsed[at].Locator
	}
	return true
}

const fieldHashLength = 12

func fieldHashes(names []string) []string {
	out := make([]string, 0, len(names))
	for _, name := range names {
		out = append(out, evidencelink.Digest([]byte(name))[:fieldHashLength])
	}
	return out
}

func (p *normalizedCharges) log() *slog.Logger {
	if p.logger == nil {
		return slog.New(slog.DiscardHandler)
	}
	return p.logger
}
