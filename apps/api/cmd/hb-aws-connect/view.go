package main

import (
	"bufio"
	"context"
	"crypto/rand"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/focusread"
)

type delivery struct {
	summary snapshot
	req     focusread.Request
	result  focusread.Result
	at      time.Time
}

type approval struct {
	code   string
	until  time.Time
	source *delivery
	reply  chan bool
}

func (o *operator) readApprovals(in io.Reader) {
	scanner := bufio.NewScanner(in)
	for scanner.Scan() {
		o.mu.Lock()
		if g := o.grant; g != nil && g.reply != nil {
			select {
			case g.reply <- scanner.Text() == g.code:
			default:
			}
		}
		o.mu.Unlock()
	}
}

func (o *operator) current(g *approval) bool {
	return g != nil && g == o.grant && !o.busy && g.source != nil && (o.last.delivery == g.source || o.last.previous == g.source) && time.Now().Before(g.until) && time.Since(g.source.at) < 20*time.Minute
}

func (o *operator) costView(w http.ResponseWriter, r *http.Request, lang string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	data := object{"L": ledgerCopy[lang], "Lang": lang, "F": flow[lang]}
	deny := func() { w.WriteHeader(403); costPage.Execute(w, data) }
	if !o.viewing || r.Header.Get("Sec-Fetch-Site") != "same-origin" || r.Header.Get("Sec-Fetch-User") != "?1" {
		deny()
		return
	}
	o.mu.Lock()
	g := o.grant
	if r.Method == "GET" && r.URL.Path == "/review" {
		source := o.last.delivery
		if r.URL.Query().Get("period") == "previous" {
			source = o.last.previous
		}
		if !o.busy && source != nil && !o.current(g) {
			g = &approval{code: rand.Text()[:10], until: time.Now().Add(time.Minute), source: source}
			o.grant = g
			data["Code"] = g.code
			data["Month"] = source.req.Period
		}
		o.mu.Unlock()
		if data["Code"] == nil {
			deny()
			return
		}
		costPage.Execute(w, data)
		return
	}
	o.mu.Unlock()
	if r.Method != "POST" || r.URL.Path != "/costs" || r.Header.Get("Origin") != "http://"+host {
		deny()
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 8192)
	if r.ParseForm() != nil {
		deny()
		return
	}
	o.mu.Lock()
	if !o.current(g) || g.reply != nil || r.PostForm.Get("code") != g.code {
		o.mu.Unlock()
		deny()
		return
	}
	save := r.PostForm.Get("save") == "1"
	if save && (g.source.summary.Currency == "" || g.source.req.SubAccountID != o.a.account) {
		o.mu.Unlock()
		deny()
		return
	}
	if save {
		fmt.Printf("SAVE UNASSIGNED monthly cost %s / manifest %.12s. ", g.source.summary.Currency, g.source.result.Manifest)
	}
	g.reply = make(chan bool, 1)
	fmt.Printf("AWS ****%s / %s / %s / revision %d. To view costs, compare the browser code and type %s before %s UTC.\n", o.a.account[8:], o.a.name, g.source.req.Period, g.source.result.Revision, g.code, g.until.UTC().Format("15:04:05"))
	o.mu.Unlock()
	defer func() {
		o.mu.Lock()
		if o.grant == g {
			o.grant = nil
		}
		o.mu.Unlock()
	}()
	ctx, cancel := context.WithDeadline(r.Context(), g.until)
	defer cancel()
	select {
	case <-ctx.Done():
		deny()
		return
	case ok := <-g.reply:
		if !ok {
			deny()
			return
		}
	}
	rows, err := focusread.Costs(ctx, g.source.req, g.source.result)
	o.mu.Lock()
	defer o.mu.Unlock()
	if err != nil || ctx.Err() != nil || !o.current(g) {
		deny()
		return
	}
	if g.source.summary.Currency != "" {
		x, e := checkpointOf(g.source, rows)
		if e != nil || x != g.source.summary {
			deny()
			return
		}
		state, e := recordMonth(o.a.root, x, save)
		if e != nil {
			state = "failed"
		}
		data["Snapshot"] = x
		data["Checkpoint"] = state
	}
	data["Period"] = g.source.req.Period
	data["Rows"] = rows
	data["Closed"] = g.source.req.Period < time.Now().UTC().Format("2006-01")
	data["Ledger"] = calculate(rows, r.PostForm, ledgerCopy[lang])
	data["Rev"] = g.source.result.Revision
	data["T"] = messages[lang]
	costPage.Execute(w, data)
}
