package server

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strconv"

	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/gate"
)

type invoiceEvidence struct {
	Request  string
	Revision uint64
	Bundle   taxBundle
}

func (s *Server) resolveInvoiceEvidence(workspace, request string) (uint64, taxBundle, error) {
	var empty taxBundle
	if s.cfg.InvoiceEvidenceDir == "" || !validRequestID(request) || workspace != s.bootWorkspace {
		return 0, empty, errTaxEvidence
	}
	file := filepath.Join(s.cfg.InvoiceEvidenceDir, "charge-"+request+".json")
	info, err := os.Lstat(file)
	if err != nil || !info.Mode().IsRegular() || runtime.GOOS != "windows" && (!owned(info) || info.Mode().Perm()&0077 != 0) {
		return 0, empty, errTaxEvidence
	}
	f, err := os.Open(file)
	if err != nil {
		return 0, empty, errTaxEvidence
	}
	defer f.Close()
	opened, err := f.Stat()
	if err != nil || !os.SameFile(info, opened) {
		return 0, empty, errTaxEvidence
	}
	const limit = 1 << 20
	raw, err := io.ReadAll(io.LimitReader(f, limit+1))
	var e invoiceEvidence
	if err != nil || len(raw) > limit || json.Unmarshal(raw, &e) != nil || e.Request != request || e.Revision == 0 || e.Bundle.Scope.Workspace != workspace || e.Bundle.ERP {
		return 0, empty, errTaxEvidence
	}
	canonical, err := json.Marshal(e)
	var compact bytes.Buffer
	if err != nil || json.Compact(&compact, raw) != nil || !bytes.Equal(compact.Bytes(), canonical) {
		return 0, empty, errTaxEvidence
	}
	return e.Revision, e.Bundle, nil
}

type invoiceTaxCommand struct{ s *Server }

func (h invoiceTaxCommand) Resolve(workspace, target string) (commands.Target, commands.Resolution) {
	return (financialChargeCommand{s: h.s, kind: "review"}).Resolve(workspace, target)
}

func (s *Server) invoiceTaxDefinition() commands.Definition {
	return commands.Definition{ID: "invoice_tax.freeze", Permission: commands.Permission{Action: gate.View, Kind: approvalKind, Fields: []string{approvalField}}, Mutating: true, Rationale: true,
		Fields: []commands.Field{{Name: "action", Type: commands.Enum, Required: true, Values: []string{"prepare", "confirm"}}, {Name: "charge_digest", Type: commands.ID, Required: true}, {Name: "revision", Type: commands.ID, Required: true}, {Name: "expected_digest", Type: commands.ID}}, Refusals: []commands.Code{commands.EvidenceStale}, Handler: invoiceTaxCommand{s}}
}

func (h invoiceTaxCommand) Apply(ctx commands.Context) (commands.Outcome, error) {
	s := h.s
	if s.cfg.InvoiceEvidenceDir == "" || s.taxBook == nil {
		return commands.Outcome{}, refuse(commands.UnsupportedCapability)
	}
	revision, err := strconv.ParseUint(ctx.Fields["revision"], 10, 64)
	if err != nil || revision == 0 || strconv.FormatUint(revision, 10) != ctx.Fields["revision"] {
		return commands.Outcome{}, refuse(commands.InvalidRequest)
	}
	op := taxOperation{Action: ctx.Fields["action"], ChargeDigest: ctx.Fields["charge_digest"], Expected: ctx.Fields["expected_digest"], Request: ctx.Target, Revision: revision}
	v, err := s.taxBook.executeLocked(s.caller, op)
	if err != nil {
		return commands.Outcome{}, refuse(commands.EvidenceStale)
	}
	return commands.Outcome{BusinessState: v.Status, ResultRevision: s.Next(), Fields: map[string]string{"digest": v.Digest, "revision": ctx.Fields["revision"]}}, nil
}
