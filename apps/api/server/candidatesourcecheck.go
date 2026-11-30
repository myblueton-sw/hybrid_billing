package server

import (
	"bytes"
	"errors"
	"fmt"
	"io"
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

func (p *normalizedCharges) checkFile(workspace, id string, body io.Reader, expect sourcefile.Expect) (*sourcefile.Held, error) {
	expect.WorkspaceID = workspace
	held, err := p.files.Check(body, expect)
	var refused *sourcefile.RefusedError
	switch {
	case errors.As(err, &refused):
		result := refused.Result
		p.log().Warn("source_file_refused", "workspace", workspace, "artifact", id, "format", string(result.Format), "size", result.Size,
			"digest", result.Digest, "reasons", result.Reasons, "field_count", len(result.Fields), "field_hashes", fieldHashes(result.Fields))
		return nil, sourceRefusal{Reasons: result.Reasons, Fields: result.Fields}
	case errors.Is(err, sourcefile.ErrBusy):
		return nil, fmt.Errorf("%w: %w", errCandidateLimit, err)
	}
	return held, err
}

func (p *normalizedCharges) keepFile(spec intake.Spec) func([]byte) (string, error) {
	if p.keeper == nil {
		return func(body []byte) (string, error) { return evidencelink.Digest(body), nil }
	}
	return func(body []byte) (string, error) { return p.keeper.keepSource(spec, body) }
}

func (p *normalizedCharges) checkSource(spec intake.Spec, prepared sourcePrepared, index int) (intake.Spec, error) {
	allow := func(field string) bool { return prepared.allow[field] }
	cost, currency := prepared.packet.CostField, prepared.packet.CurrencyField
	held, err := p.checkFile(spec.Subject.WorkspaceID, spec.ID, bytes.NewReader(prepared.bodies[index]), sourcefile.Expect{Layout: sourcefile.Cells, Allow: allow,
		Required: []string{cost, currency}, Amount: cost, Currency: currency, Profile: p.sourceProfile})
	if err != nil {
		return spec, err
	}
	result := held.Result()
	stored, lookup := p.intake.Artifact(spec.Subject.WorkspaceID, spec.ID)
	exists := lookup == nil
	if result.Digest != spec.Bytes || result.Size != spec.Size || result.Expanded != spec.Expanded || !locateRows(held.Rows(), prepared, index) ||
		exists && stored.Spec.Bytes != result.Digest {
		held.Wipe()
		return spec, errCandidateInvalid
	}
	spec.Scan, spec.Syntax, spec.Bodies = result.Scan, result.Syntax, result.Bodies
	if err := held.Commit(p.keepFile(spec)); err != nil {
		return spec, err
	}
	if exists && stored.Unavailable {
		if err := p.intake.Reattach(spec.Subject.WorkspaceID, spec.ID, result.Digest); err != nil {
			return spec, err
		}
	}
	return spec, nil
}

func (p *normalizedCharges) reattachSource(workspace, id string, body []byte, expect sourcefile.Expect) error {
	stored, err := p.intake.Artifact(workspace, id)
	if err != nil {
		return err
	}
	held, err := p.checkFile(workspace, id, bytes.NewReader(body), expect)
	if err != nil {
		return err
	}
	return p.reattachHeld(stored, held)
}

func (p *normalizedCharges) reattachHeld(stored intake.ArtifactView, held *sourcefile.Held) error {
	result := held.Result()
	if result.Digest != stored.Spec.Bytes || result.Size != stored.Spec.Size {
		held.Wipe()
		return fmt.Errorf("%w: the bytes differ from the registered original", intake.ErrConflict)
	}
	if err := held.Commit(p.keepFile(stored.Spec)); err != nil {
		return err
	}
	return p.intake.Reattach(stored.Spec.Subject.WorkspaceID, stored.Spec.ID, result.Digest)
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

func asRefusal(err error, into *sourceRefusal) bool { return errors.As(err, into) }
