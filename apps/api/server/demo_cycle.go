package server

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/myblueton-sw/hybrid_billing/apps/api/demoload"
	"github.com/myblueton-sw/hybrid_billing/modules/issuance"
)

var cyclePeriods = []string{"2026-01", "2026-02"}

type cycleReceipt struct {
	Account, Provider, Period, Version, Schema string
	Data                                       demoload.SampleMonth
}
type cycleSource struct {
	Access   sampleAccess
	Received int64
	Receipts map[string]cycleReceipt
}
type cycleClose struct {
	Result                      cycleSummary
	Digest, SettledBy, IssuedBy string
	SettledAt                   time.Time
	Invoice                     *issuance.Snapshot
}
type cycleBook struct {
	Version, Revision int
	Workspace         string
	Paused            bool
	Sources           map[string]cycleSource
	Mapping           map[string]string
	Closed            map[string]cycleClose
}
type cycleFile struct {
	Book   cycleBook
	Digest string
}
type demoCycle struct {
	file    string
	book    cycleBook
	failure error
}
type cycleCommand struct {
	Action, Period, Provider, Target string
	Revision                         int
}

func cycleDigest(v any) string {
	b, _ := json.Marshal(v)
	return fmt.Sprintf("%x", sha256.Sum256(b))
}
func openCycle(dir string) *demoCycle {
	c := &demoCycle{file: filepath.Join(dir, "sample-cycle-v1.json"), book: cycleBook{1, 1, SampleWorkspace, false, map[string]cycleSource{}, map[string]string{}, map[string]cycleClose{}}}
	info, err := os.Lstat(c.file)
	if errors.Is(err, os.ErrNotExist) {
		return c
	}
	c.failure = errors.New("sample cycle unavailable")
	if err != nil || !info.Mode().IsRegular() || info.Size() > 2*simulationMax {
		return c
	}
	data, err := os.ReadFile(c.file)
	var f cycleFile
	if err == nil && strictDecode(data, &f) == nil && cycleDigest(f.Book) == f.Digest && f.Book.valid() {
		c.book = f.Book
		c.failure = nil
	}
	return c
}
func cycleAccess(p demoload.FocusProfile) sampleAccess {
	a := *sampleIdentity(p, "connect")
	a.Target = p.ID + "/" + p.Route + "/" + cyclePeriods[0] + "/" + cyclePeriods[1]
	return a
}
func (b cycleBook) valid() bool {
	if b.Version != 1 || b.Revision < 1 || b.Workspace != SampleWorkspace || b.Sources == nil || b.Mapping == nil || b.Closed == nil {
		return false
	}
	for id, s := range b.Sources {
		p, ok := sourceProfile(id)
		if !ok || s.Access != cycleAccess(p) || s.Access.Grant == "" || s.Received < 0 || s.Received == 0 && len(s.Receipts) != 0 || s.Received != 0 && len(s.Receipts) != 2 {
			return false
		}
	}
	mappings, closed := 0, 0
	numbers := map[string]bool{}
	for _, period := range cyclePeriods {
		result, err := b.summary(period)
		if err != nil {
			return false
		}
		for _, v := range result.Lines {
			if v.Target != "" && v.Target != "auto" {
				mappings++
			}
		}
		x, ok := b.Closed[period]
		if !ok {
			continue
		}
		closed++
		if !result.ready() || cycleDigest(result) != x.Digest || cycleDigest(x.Result) != x.Digest || x.SettledBy == "" || x.SettledAt.IsZero() {
			return false
		}
		if x.Invoice != nil {
			i := x.Invoice
			if numbers[i.Number] || i.Workspace != SampleWorkspace || i.Digest == "" || x.IssuedBy == "" || cycleDigest(i.Draft) != cycleDigest(cycleDraft(result)) {
				return false
			}
			var n int64
			if _, err := fmt.Sscanf(i.Number, "DEMO-%d", &n); err != nil || n < 1 || n > 2 {
				return false
			}
			expected, err := issueCycle(result, n, i.IssuedAt)
			if err != nil || cycleDigest(expected) != cycleDigest(*i) {
				return false
			}
			numbers[i.Number] = true
		} else if x.IssuedBy != "" {
			return false
		}
	}
	for n := 1; n <= len(numbers); n++ {
		if !numbers[fmt.Sprintf("DEMO-%06d", n)] {
			return false
		}
	}
	return mappings == len(b.Mapping) && closed == len(b.Closed)
}
func (c *demoCycle) save(b cycleBook) error {
	b.Revision++
	data, err := json.Marshal(cycleFile{b, cycleDigest(b)})
	if err != nil || len(data) > 2*simulationMax {
		return errSimulation
	}
	f, err := os.CreateTemp(filepath.Dir(c.file), ".sample-cycle-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err = f.Write(data); err == nil {
		err = f.Sync()
	}
	if e := f.Close(); err == nil {
		err = e
	}
	if err == nil {
		err = os.Rename(f.Name(), c.file)
	}
	if err == nil {
		c.book = b
	}
	return err
}
func (b cycleBook) pending() int {
	n := 0
	for _, s := range b.Sources {
		if s.Received == 0 {
			n++
		}
	}
	return n
}
func (c *demoCycle) tick(now time.Time) error {
	b := c.book
	if c.failure != nil || b.Paused || b.pending() == 0 {
		return c.failure
	}
	b.Sources = maps.Clone(b.Sources)
	count := 0
	for _, p := range demoload.FocusProfiles() {
		s, ok := b.Sources[p.ID]
		if !ok || s.Received != 0 {
			continue
		}
		if s.Access != cycleAccess(p) || s.Access.Grant == "" {
			return errSimulation
		}
		s.Receipts = map[string]cycleReceipt{}
		for _, period := range cyclePeriods {
			d, err := p.SampleMonth(period)
			if err != nil {
				return err
			}
			r := cycleReceipt{p.Account(), p.ID, period, p.Version, cycleDigest(p.Columns()), d}
			if _, err = allocateReceipt(p, period, r, "auto"); err != nil {
				return err
			}
			s.Receipts[period] = r
		}
		s.Received = now.Unix()
		b.Sources[p.ID] = s
		count++
		if count == 3 {
			break
		}
	}
	return c.save(b)
}
func (c *demoCycle) change(cmd cycleCommand, actor string, now time.Time) error {
	b := c.book
	if c.failure != nil {
		return c.failure
	}
	if actor == "" {
		return errSimulation
	}
	if cmd.Revision != b.Revision {
		return errSimulationConflict
	}
	if cmd.Action != "map" && cmd.Target != "" || cmd.Action != "map" && cmd.Action != "connect" && cmd.Provider != "" {
		return errSimulation
	}
	switch cmd.Action {
	case "connect":
		if cmd.Period != "" {
			return errSimulation
		}
		b.Sources = maps.Clone(b.Sources)
		for _, p := range demoload.FocusProfiles() {
			if cmd.Provider != "all" && cmd.Provider != p.ID {
				continue
			}
			if _, ok := b.Sources[p.ID]; ok {
				continue
			}
			if sampleIdentity(p, "connect").check(p) != "" {
				return errSimulation
			}
			b.Sources[p.ID] = cycleSource{Access: cycleAccess(p)}
		}
		if len(b.Sources) == len(c.book.Sources) {
			return errSimulation
		}
	case "pause", "resume":
		if cmd.Period != "" || b.pending() == 0 || b.Paused == (cmd.Action == "pause") {
			return errSimulation
		}
		b.Paused = !b.Paused
	case "map", "settle", "issue":
		if !slices.Contains(cyclePeriods, cmd.Period) {
			return errSimulation
		}
		x, closed := b.Closed[cmd.Period]
		if closed != (cmd.Action == "issue") || x.Invoice != nil {
			return errSimulationConflict
		}
		b.Closed = maps.Clone(b.Closed)
		switch cmd.Action {
		case "map":
			if b.Sources[cmd.Provider].Received == 0 || !eligibleCycle(cmd.Provider) || !slices.Contains([]string{"auto", "checkout", "insights", "shared", "unmapped"}, cmd.Target) {
				return errSimulation
			}
			b.Mapping = maps.Clone(b.Mapping)
			key := cmd.Period + "/" + cmd.Provider
			if cmd.Target == "auto" {
				delete(b.Mapping, key)
			} else {
				b.Mapping[key] = cmd.Target
			}
		case "settle":
			result, err := b.summary(cmd.Period)
			if err != nil || !result.ready() {
				return errSimulationConflict
			}
			b.Closed[cmd.Period] = cycleClose{Result: result, Digest: cycleDigest(result), SettledBy: actor, SettledAt: now.UTC()}
		case "issue":
			n := int64(1)
			for _, v := range b.Closed {
				if v.Invoice != nil {
					n++
				}
			}
			doc, err := issueCycle(x.Result, n, now.UTC())
			if err != nil {
				return err
			}
			x.Invoice = &doc
			x.IssuedBy = actor
			b.Closed[cmd.Period] = x
		}
	default:
		return errSimulation
	}
	return c.save(b)
}
