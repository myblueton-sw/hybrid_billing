package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

type cloudState struct {
	Name, State, Last, Period string
	Rows                      int64
}
type cloudSet struct {
	mu     sync.Mutex
	states map[string]cloudState
}

func (set *cloudSet) update(p string, err error, m cloudMonth) {
	set.mu.Lock()
	defer set.mu.Unlock()
	st := set.states[p]
	st.Name = p
	st.State = "ok"
	if err != nil {
		st.State = err.Error()
	} else {
		st.Rows = m.Rows
		st.Period = m.Period
		st.Last = time.Now().UTC().Format("2006-01-02 15:04 UTC")
	}
	set.states[p] = st
}
func persistCloud(dir string, m cloudMonth) error {
	raw, e := json.Marshal(m)
	if e != nil || len(raw) > 64<<20 {
		return invalidDelivery
	}
	target := filepath.Join(dir, m.Source+"-"+m.Period+".json")
	if st, e := os.Lstat(target); e == nil {
		if !st.Mode().IsRegular() || st.Mode().Perm() != 0600 || st.Size() > 64<<20 {
			return unsafeScope
		}
		prior, e := os.ReadFile(target)
		if e != nil {
			return invalidDelivery
		}
		if hashBytes(prior) == hashBytes(raw) {
			return nil
		}
	} else if !os.IsNotExist(e) {
		return invalidDelivery
	}
	f, e := os.CreateTemp(dir, ".month-")
	if e != nil {
		return invalidDelivery
	}
	defer os.Remove(f.Name())
	_, e = f.Write(raw)
	if e == nil {
		e = f.Sync()
	}
	if f.Close() != nil || e != nil || os.Rename(f.Name(), target) != nil {
		return invalidDelivery
	}
	return nil
}
func (c callCLI) match(ctx context.Context, p, pin string) (cloudSource, error) {
	choices, e := c.discover(ctx, p)
	if e != nil {
		return cloudSource{}, e
	}
	var s cloudSource
	for _, v := range choices {
		if v.fingerprint() == pin {
			if s.Provider != "" {
				return s, unsafeScope
			}
			s = v
		}
	}
	if s.Provider == "" {
		return s, unsafeScope
	}
	return s, nil
}
func (c callCLI) poll(dir, p, pin string, start time.Time) (cloudMonth, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Minute)
	defer cancel()
	s, e := c.match(ctx, p, pin)
	if e != nil {
		return cloudMonth{}, e
	}
	m, e := c.collect(ctx, s, start)
	if e != nil {
		return cloudMonth{}, e
	}
	if _, e = c.match(ctx, p, pin); e != nil {
		return cloudMonth{}, e
	}
	return m, persistCloud(dir, m)
}
func (c callCLI) bind(dir, p string) (string, error) {
	file := filepath.Join(dir, p+".pin")
	if st, e := os.Lstat(file); e == nil {
		if !st.Mode().IsRegular() || st.Mode().Perm() != 0600 || st.Size() != 64 {
			return "", unsafeScope
		}
		raw, e := os.ReadFile(file)
		if e != nil {
			return "", unsafeScope
		}
		return string(raw), nil
	} else if !os.IsNotExist(e) {
		return "", unsafeScope
	}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	choices, e := c.discover(ctx, p)
	if e != nil {
		return "", e
	}
	if len(choices) == 0 {
		return "", noSource
	}
	stat, e := os.Stdin.Stat()
	if e != nil || stat.Mode()&os.ModeCharDevice == 0 {
		return "", noSource
	}
	for i, v := range choices {
		fmt.Printf("%d. %s tenant=%q project=%q principal=%q location=%q dataset=%q container=%q name=%q path=%q\n", i+1, p, v.Tenant, v.Project, v.Principal, v.Region, v.Dataset, v.Container, v.Name, v.Prefix)
	}
	fmt.Println("Hourly FOCUS reads (current UTC month, local private summaries). Storage requests or BigQuery queries (1 GiB/query maximum) may incur charges. Enter source number to approve, 0 to skip.")
	var n int
	if _, e = fmt.Scanln(&n); e != nil || n < 1 || n > len(choices) {
		return "", noSource
	}
	pin := choices[n-1].fingerprint()
	f, e := os.OpenFile(file, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if e != nil {
		return "", unsafeScope
	}
	_, e = f.WriteString(pin)
	if f.Close() != nil || e != nil {
		return "", unsafeScope
	}
	return pin, nil
}
func (o *operator) enableClouds(list string, c callCLI) {
	set := &o.clouds
	set.states = map[string]cloudState{}
	dir := filepath.Join(o.a.root, "private")
	for _, provider := range strings.Split(list, ",") {
		if provider == "" {
			continue
		}
		pin, e := c.bind(dir, provider)
		if e != nil {
			set.update(provider, e, cloudMonth{})
			continue
		}
		set.update(provider, fmt.Errorf("busy"), cloudMonth{})
		go func(p, key string) {
			for {
				now := time.Now().UTC()
				start := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
				m, e := c.poll(dir, p, key, start)
				set.update(p, e, m)
				time.Sleep(time.Hour)
			}
		}(provider, pin)
	}
}
