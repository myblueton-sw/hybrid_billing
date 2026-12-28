package main

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/myblueton-sw/hybrid_billing/modules/focusread"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

type candidate struct {
	Provider, Pin, Profile, Account, Label string
	Expires                                time.Time
}
type revision struct {
	Period, Hash string
	At           time.Time
	Rows         int64
}
type subscription struct {
	ID            string
	Config        candidate
	State         string
	Next, Checked time.Time
	History       []revision
}

func statusCode(e error) string {
	for _, v := range []error{noCLI, loginNeeded, noSource, unsafeScope, noFiles, invalidDelivery} {
		if errors.Is(e, v) {
			return v.Error()
		}
	}
	return "failed"
}
func masked(s string) string {
	if len(s) <= 4 {
		return "••••"
	}
	return "••••" + s[len(s)-4:]
}
func awsScope(ctx context.Context, profile, primary string) (candidate, *agent, stack, error) {
	var empty candidate
	if !identifier.MatchString(profile) {
		return empty, nil, stack{}, unsafeScope
	}
	a := &agent{profile: profile, currentOnly: true}
	var who struct{ Account, Arn string }
	if e := callCLI(invoke).read(ctx, &who, "aws", "--profile", profile, "--region", region, "--no-cli-pager", "sts", "get-caller-identity", "--output", "json"); e != nil {
		return empty, nil, stack{}, e
	}
	if who.Account == primary {
		return empty, nil, stack{}, errors.New("primary")
	}
	a.account = who.Account
	a.principal = who.Arn
	if e := a.init(ctx); e != nil {
		return empty, nil, stack{}, loginNeeded
	}
	s, e := a.lookup(ctx)
	if e != nil || s.StackStatus != "CREATE_COMPLETE" {
		return empty, nil, stack{}, noSource
	}
	sort.Slice(s.Outputs, func(i, j int) bool { return s.Outputs[i].OutputKey < s.Outputs[j].OutputKey })
	b, _ := json.Marshal([]any{who, s})
	return candidate{Provider: "aws", Pin: hashBytes(b), Profile: profile, Account: who.Account, Label: profile + " · " + masked(who.Account)}, a, s, nil
}
func discoverSources(ctx context.Context, provider, primary string) ([]candidate, error) {
	var out []candidate
	if provider == "aws" {
		raw, e := invoke(ctx, "aws", "configure", "list-profiles")
		if e != nil {
			return nil, e
		}
		var last error = noSource
		for _, name := range strings.Split(strings.TrimSpace(string(raw)), "\n") {
			if ctx.Err() != nil {
				return nil, loginNeeded
			}
			x, _, _, err := awsScope(ctx, strings.TrimSpace(name), primary)
			if err != nil {
				if err.Error() != "primary" {
					last = err
				}
				continue
			}
			out = append(out, x)
		}
		if len(out) == 0 {
			return nil, last
		}
	} else {
		sources, e := callCLI(invoke).discover(ctx, provider)
		if e != nil {
			return nil, e
		}
		for _, s := range sources {
			name := strings.TrimSpace(s.Name + " " + s.Dataset + " " + s.Region)
			out = append(out, candidate{Provider: provider, Pin: s.fingerprint(), Label: name + " · " + masked(s.Tenant)})
		}
	}
	if len(out) == 0 {
		return nil, noSource
	}
	return out, nil
}
func collectSubscription(primary string, s subscription, now time.Time) (cloudMonth, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Minute)
	defer cancel()
	start := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
	cfg := s.Config
	var m cloudMonth
	if cfg.Provider == "aws" {
		pin, a, stack, e := awsScope(ctx, cfg.Profile, primary)
		if e != nil {
			return m, e
		}
		if pin.Pin != cfg.Pin || pin.Account != cfg.Account {
			return m, unsafeScope
		}
		var req focusread.Request
		var history []*delivery
		result, e := a.collect(ctx, stack, &req, &history)
		if e != nil {
			return m, e
		}
		if result.State == focusread.Awaiting {
			return m, noFiles
		}
		if result.State != focusread.Complete || req.Period != start.Format("2006-01") {
			return m, invalidDelivery
		}
		rows, e := focusread.Costs(ctx, req, result)
		if e != nil {
			return m, e
		}
		m = cloudMonth{Source: cfg.Pin, Period: req.Period, Groups: map[string]string{}}
		for _, row := range rows {
			if !row.Total {
				if err := m.add("linked", a.account, row.Service, row.Currency, row.Amount, 1); err != nil {
					return m, err
				}
			}
		}
		if len(m.Groups) == 0 {
			return m, invalidDelivery
		}
		m.Rows = result.Rows
		after, _, _, e := awsScope(ctx, cfg.Profile, primary)
		if e != nil || after.Pin != cfg.Pin {
			return m, unsafeScope
		}
		return m, nil
	}
	cli := callCLI(invoke)
	src, e := cli.match(ctx, cfg.Provider, cfg.Pin)
	if e != nil {
		return m, e
	}
	m, e = cli.collect(ctx, src, start)
	if e != nil {
		return m, e
	}
	if _, e = cli.match(ctx, cfg.Provider, cfg.Pin); e != nil {
		return cloudMonth{}, unsafeScope
	}
	return m, nil
}
func (w *workspace) changeSource(d *journal, a action, now time.Time) string {
	if a.Op == "connect" {
		c, ok := w.choices[a.ID]
		if !ok || !c.Expires.After(now) || c.Account == w.primary || len(d.Sources) >= 100 {
			return "invalid"
		}
		for _, s := range d.Sources {
			if s.Config.Pin == c.Pin || c.Provider == "aws" && c.Account == s.Config.Account {
				return "duplicate"
			}
		}
		d.Sources = append(d.Sources, subscription{ID: nonce(), Config: c, Next: now, State: "scheduled"})
		return ""
	}
	for i, s := range d.Sources {
		if s.ID != a.ID {
			continue
		}
		if a.Op == "pause" {
			d.Sources[i].State = "paused"
			return ""
		}
		if w.collecting[s.ID] || a.Op == "refresh" && s.State == "paused" {
			return "busy"
		}
		d.Sources[i].State = "scheduled"
		d.Sources[i].Next = now
		return ""
	}
	return "invalid"
}
func (w *workspace) due(now time.Time) []subscription {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.fenced {
		return nil
	}
	var tasks []subscription
	for _, s := range w.db.Sources {
		if !w.collecting[s.ID] && s.State != "paused" && !s.Next.After(now) {
			tasks = append(tasks, s)
			w.collecting[s.ID] = true
		}
	}
	return tasks
}
func (w *workspace) finish(job subscription, m cloudMonth, err error, started, now time.Time) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	defer delete(w.collecting, job.ID)
	d := w.clone()
	for i := range d.Sources {
		s := &d.Sources[i]
		if s.ID != job.ID || s.State == "paused" {
			continue
		}
		s.Checked = now
		s.Next = now.Add(time.Hour)
		if s.Config.Provider == "aws" {
			s.Next = now.Add(15 * time.Minute)
		}
		if err == nil && (m.Source != s.Config.Pin || m.Period != started.UTC().Format("2006-01") || m.Rows < 1 || len(m.Groups) == 0) {
			err = invalidDelivery
		}
		if err == nil {
			b, e := json.Marshal(m)
			if e != nil || len(b) > 64<<20 {
				err = invalidDelivery
			} else {
				h := hashBytes(b)
				prev := ""
				for _, x := range s.History {
					if x.Period == m.Period {
						prev = x.Hash
					}
				}
				if prev != h {
					err = atomicRecord(w.dir, h+".json", b)
					if err == nil {
						s.History = append(s.History, revision{m.Period, h, now, m.Rows})
					}
				}
			}
		}
		if err != nil {
			s.State = statusCode(err)
		} else {
			s.State = "received"
		}
		return w.commit(d)
	}
	return nil
}
func (w *workspace) schedule(ctx context.Context) {
	timer := time.NewTicker(5 * time.Second)
	defer timer.Stop()
	for {
		for _, job := range w.due(time.Now().UTC()) {
			w.mu.Lock()
			active := false
			for _, s := range w.db.Sources {
				if s.ID == job.ID && s.State != "paused" && !w.fenced && ctx.Err() == nil {
					active = true
				}
			}
			if !active {
				delete(w.collecting, job.ID)
			}
			w.mu.Unlock()
			if !active {
				continue
			}
			now := time.Now().UTC()
			m, e := w.poll(job, now)
			if w.finish(job, m, e, now, time.Now().UTC()) != nil {
				time.Sleep(time.Minute)
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
		}
	}
}
func (w *workspace) results(id string) ([]object, error) {
	for _, s := range w.db.Sources {
		if id != s.ID {
			continue
		}
		latest := map[string]revision{}
		for _, r := range s.History {
			latest[r.Period] = r
		}
		var out []object
		for _, r := range latest {
			var m cloudMonth
			if len(r.Hash) != 64 || !identifier.MatchString(r.Hash) || readRecord(filepath.Join(w.dir, r.Hash+".json"), 64<<20, &m) != nil {
				return nil, invalidDelivery
			}
			b, _ := json.Marshal(m)
			if hashBytes(b) != r.Hash || m.Period != r.Period || m.Source != s.Config.Pin {
				return nil, invalidDelivery
			}
			for key, value := range m.Groups {
				var fields []string
				if json.Unmarshal([]byte(key), &fields) != nil || len(fields) != 4 {
					return nil, invalidDelivery
				}
				account := fields[0]
				if s.Config.Provider == "aws" {
					account = fields[1]
				}
				scoped, _ := json.Marshal([]string{id, fields[0], fields[1]})
				out = append(out, object{"period": m.Period, "scope": s.Config.Provider, "sub": masked(fields[1]), "account": masked(account), "key": hashBytes(scoped), "service": fields[2], "currency": fields[3], "amount": value})
			}
		}
		return out, nil
	}
	return nil, unsafeScope
}
