package server

import (
	"math/big"
	"path/filepath"
	"time"
)

const sampleReissues = "@sample-reissues"

func (s *Server) publicationPath() string {
	if s.cfg.PortalPublication == sampleReissues {
		return filepath.Join(s.cfg.Data, "sample-reissues.json")
	}
	return s.cfg.PortalPublication
}

func matchesPortalDraft(d portalRelease, doc *correctionDoc) bool {
	v := d.Invoice
	if doc == nil || doc.Draft == "" || d.Draft != doc.Draft || !validPlanHash(d.DraftDigest) || d.DraftDigest != doc.DraftDigest || d.Customer != doc.Customer || v.Period != doc.Period || v.Currency != doc.Currency {
		return false
	}
	total, ok := correctionParse(v.Total, doc.Scale)
	if !ok || correctionFormat(total, doc.Scale) != doc.Total {
		return false
	}
	tax, ok := correctionParse(v.Tax, doc.Scale)
	if !ok {
		return false
	}
	sum := new(big.Int)
	i := 0
	for _, line := range doc.Lines {
		amount, ok := correctionParse(line.Amount, doc.Scale)
		if !ok {
			return false
		}
		if line.Tax {
			sum.Add(sum, amount)
			continue
		}
		if i >= len(v.Lines) {
			return false
		}
		value, ok := correctionParse(v.Lines[i].Amount, doc.Scale)
		if !ok || value.Cmp(amount) != 0 {
			return false
		}
		i++
	}
	return i == len(v.Lines) && sum.Cmp(tax) == 0
}

func (s *Server) appliedReissue(workspace string, old, next portalRelease) *correctionEntry {
	if s == nil || s.held() || s.corrections == nil || s.corrections.failed || old.Workspace != workspace || next.Workspace != workspace || old.Customer != next.Customer || old.Invoice.Number != next.Replaces {
		return nil
	}
	sp := s.corrections.spaces[workspace]
	if sp == nil {
		return nil
	}
	st := sp.docs[old.Draft]
	if st == nil || st.replacedIn == "" || st.replacedBy != next.Draft {
		return nil
	}
	e := sp.entries[st.replacedIn]
	if e == nil || e.state != correctionStateApplied || e.request.Workspace != workspace || e.request.Kind != correctionKindReissue || !matchesPortalDraft(old, e.request.Original) || !matchesPortalDraft(next, e.request.Replacement) {
		return nil
	}
	return e
}

func (s *Server) releasedDocuments(g portalGrant, now time.Time) []portalRelease {
	docs := make([]portalRelease, 0, len(g.Documents))
	visible := map[string]portalRelease{}
	pending := []portalRelease{}
	for _, d := range g.Documents {
		if d.Release == "scheduled_snapshot" {
			if s == nil {
				continue
			}
			release, ok := s.scheduledRelease(g, d, now)
			if !ok {
				continue
			}
			d = release
		}
		if d.Release == "on_reissue" {
			pending = append(pending, d)
			continue
		}
		docs = append(docs, d)
		visible[d.Invoice.Number] = d
	}
	for len(pending) > 0 {
		remaining := pending[:0]
		for _, d := range pending {
			old, found := visible[d.Replaces]
			if !found {
				remaining = append(remaining, d)
				continue
			}
			e := s.appliedReissue(g.Workspace, old, d)
			if e == nil || e.approved.IsZero() || e.approved.After(now) || d.State != "issued" || d.Customer != g.Customer {
				continue
			}
			d.Invoice.Issued = e.approved.UTC().Format(time.DateOnly)
			if !validPortalInvoice(d.Invoice, now) {
				continue
			}
			d.Release = "released"
			docs = append(docs, d)
			visible[d.Invoice.Number] = d
		}
		if len(remaining) == len(pending) {
			break
		}
		pending = remaining
	}
	return docs
}

type portalResolution struct {
	evidence, number string
	requested        time.Time
}

func (s *Server) portalResolutions(g portalGrant) map[string]portalResolution {
	result := map[string]portalResolution{}
	docs := map[string]portalRelease{}
	for _, d := range g.Documents {
		docs[d.Invoice.Number] = d
	}
	for _, d := range g.Documents {
		if d.Replaces == "" {
			continue
		}
		if e := s.appliedReissue(g.Workspace, docs[d.Replaces], d); e != nil {
			result[d.Replaces] = portalResolution{e.request.Evidence, d.Invoice.Number, e.requested}
		}
	}
	return result
}

func (b *portalCaseBook) resolveReissues(links map[string]portalResolution, operator bool, c portalCaseCommand) bool {
	for i := range b.rows {
		r := &b.rows[i]
		if r.Kind != "dispute" || r.Reply == "reviewed" {
			continue
		}
		id, _ := normalizedDigest([]string{r.Document, r.ID})
		ref := "case-" + id[:32]
		if operator {
			r.Reference = ref
		}
		link, ok := links[r.Document]
		opened := b.events[id].At
		if !ok || opened.IsZero() || opened.After(link.requested) || link.evidence != ref {
			continue
		}
		if c.Reply != "" && c.Document == r.Document && c.ID == r.ID && r.Reply != c.Reply {
			return false
		}
		r.Reply = "reissued"
		r.Reference = ""
		if !operator {
			r.Reissued = link.number
		}
	}
	return true
}
