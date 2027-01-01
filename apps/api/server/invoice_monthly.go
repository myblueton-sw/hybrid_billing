package server

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"time"
)

const pacificZone = "America/Los_Angeles"

type monthlyPlan struct {
	Workspace, Contract, Currency, Zone string
	Day, Hour, Minute                   int
}

func (p monthlyPlan) due(period string) (time.Time, error) {
	month, err := time.Parse("2006-01", period)
	r, ok := selfRegion(p.Currency)
	if err != nil || !ok || (p.Zone != r.Zone && !(p.Currency == "USD" && p.Zone == pacificZone)) || p.Day < 1 || p.Day > 31 || p.Hour < 0 || p.Hour > 23 || p.Minute < 0 || p.Minute > 59 {
		return time.Time{}, ErrConfig
	}
	loc, err := time.LoadLocation(p.Zone)
	if err != nil {
		return time.Time{}, ErrConfig
	}
	return p.localDue(month, loc)
}

func (p monthlyPlan) localDue(month time.Time, loc *time.Location) (time.Time, error) {
	next := month.AddDate(0, 1, 0)
	day := min(p.Day, next.AddDate(0, 1, -1).Day())
	at := time.Date(next.Year(), next.Month(), day, p.Hour, p.Minute, 0, 0, loc)
	if at.Day() != day || at.Hour() != p.Hour || at.Minute() != p.Minute || at.Add(time.Hour).Hour() == p.Hour || at.Add(-time.Hour).Hour() == p.Hour {
		return time.Time{}, ErrConfig
	}
	return at, nil
}

func (m mandate) validSchedule() bool {
	plan, p := m.Plan, m.Policy
	region, ok := selfRegion(plan.Currency)
	if !ok || (!m.Managed && plan.Zone != region.Zone) || p.First > p.Last {
		return false
	}
	for _, period := range []string{p.First, p.Last} {
		if _, err := plan.due(period); err != nil {
			return false
		}
	}
	if plan.Zone == pacificZone && (plan.Hour == 1 || plan.Hour == 2) {
		loc, err := time.LoadLocation(plan.Zone)
		if err != nil {
			return false
		}
		first, _ := time.Parse("2006-01", p.First)
		last, _ := time.Parse("2006-01", p.Last)
		for month := first.AddDate(0, 1, 0); month.Before(last); month = month.AddDate(0, 1, 0) {
			if _, err := plan.localDue(month, loc); err != nil {
				return false
			}
		}
	}
	return true
}

func monthlyDir(dir string) bool {
	info, err := os.Lstat(dir)
	return err == nil && info.IsDir() && (runtime.GOOS == "windows" || owned(info) && info.Mode().Perm()&0077 == 0)
}
func (s *Server) monthlyTime(v scheduledInvoice, now time.Time) (time.Time, string, error) {
	dir := s.cfg.InvoicePlanDir
	if !monthlyDir(dir) || s.financialIssuance == nil || !validRequestID(v.contract) || !filepath.IsLocal("plan-"+v.contract+".json") {
		return time.Time{}, "", ErrConfig
	}
	d := s.financialIssuance.drafts[v.draft]
	if d.Workspace != v.workspace || d.Application == nil || d.Digest != v.digest || d.Application.Source.Basis.Contract.ContractID != v.contract {
		return time.Time{}, "", ErrConfig
	}
	path := filepath.Join(dir, "plan-"+v.contract+".json")
	st, err := os.Lstat(path)
	if err != nil || !st.Mode().IsRegular() || runtime.GOOS != "windows" && (!owned(st) || st.Mode().Perm()&0077 != 0) {
		return time.Time{}, "", ErrConfig
	}
	f, err := os.Open(path)
	if err != nil {
		return time.Time{}, "", ErrConfig
	}
	defer f.Close()
	if opened, e := f.Stat(); e != nil || !os.SameFile(st, opened) {
		return time.Time{}, "", ErrConfig
	}
	raw, err := io.ReadAll(io.LimitReader(f, 4097))
	var p monthlyPlan
	if err != nil || len(raw) > 4096 || json.Unmarshal(raw, &p) != nil || p.Workspace != v.workspace || p.Contract != v.contract || p.Currency != d.Draft.Currency || p.Zone != d.Application.Configuration.Spec.Zone {
		return time.Time{}, "", ErrConfig
	}
	canonical, err := json.Marshal(p)
	var compact bytes.Buffer
	if err != nil || json.Compact(&compact, raw) != nil || !bytes.Equal(compact.Bytes(), canonical) {
		return time.Time{}, "", ErrConfig
	}
	at, err := p.due(d.Application.Source.Basis.Period)
	if err != nil {
		return time.Time{}, "", err
	}
	due := v.due
	if due.IsZero() {
		due = at
		if !due.After(now) {
			due = now.Truncate(time.Second).Add(time.Second)
		}
	}
	end := time.Date(at.Year(), at.Month(), at.Day()+1, 0, 0, 0, 0, at.Location())
	if due.Before(at) || !due.Before(end) || !now.Before(end) {
		return time.Time{}, "", ErrConfig
	}
	digest, err := normalizedDigest(p)
	return due.UTC(), digest, err
}

func (s *Server) claimInvoicePeriod(ws, contract, period, draft, digest, job string) error {
	dir := s.cfg.InvoicePlanDir
	if dir == "" {
		return nil
	}
	if !monthlyDir(dir) {
		return ErrConfig
	}
	key, err := normalizedDigest([]string{ws, contract, period})
	if err != nil {
		return err
	}
	data, err := json.Marshal(struct{ Workspace, Contract, Period, Draft, Digest, Job string }{ws, contract, period, draft, digest, job})
	if err != nil {
		return err
	}
	return exclusiveInvoiceFile(dir, "claim-"+key+".json", data)
}
func exclusiveInvoiceFile(dir, name string, data []byte) error {
	f, err := os.OpenFile(filepath.Join(dir, name), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	if _, err = f.Write(data); err == nil {
		err = f.Sync()
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err == nil && runtime.GOOS != "windows" {
		parent, e := os.Open(dir)
		if e != nil {
			return e
		}
		defer parent.Close()
		return parent.Sync()
	}
	return err
}
