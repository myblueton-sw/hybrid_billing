package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"github.com/myblueton-sw/hybrid_billing/modules/focusread"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const host = "127.0.0.1:5281"

type status struct {
	history            []monthEntry
	Console            bool
	Previous           string
	previous           *delivery
	delivery           *delivery
	State, Issue, When string
	Rows               int64
	Files, Revision    int
}
type operator struct {
	clouds        cloudSet
	a             *agent
	viewing       bool
	grant         *approval
	mu            sync.Mutex
	last          status
	allowed, busy bool
	wake          chan bool
}

func (o *operator) check(ctx context.Context, deploy bool) status {
	a := o.a
	failure := func(err error) status { return status{State: "failed", Issue: err.Error()} }
	if err := a.identity(ctx); err != nil {
		return failure(err)
	}
	s, err := a.lookup(ctx)
	if errors.Is(err, errMissing) {
		if !deploy {
			return status{State: "ready"}
		}
		o.mu.Lock()
		o.last.State = "approval"
		o.mu.Unlock()
		fmt.Printf("Deploy a dedicated AWS FOCUS stack in ****%s (%s), including a read-only role and S3 storage? Type deploy within 2 minutes to approve.\n", a.account[8:], region)
		confirmation := make(chan bool, 1)
		go func() {
			line, err := bufio.NewReader(os.Stdin).ReadString('\n')
			confirmation <- err == nil && (line == "deploy\n" || line == "deploy\r\n")
		}()
		select {
		case approved := <-confirmation:
			if !approved {
				return status{State: "ready"}
			}
		case <-time.After(2 * time.Minute):
			return status{State: "ready"}
		}
		o.mu.Lock()
		o.last.State = "creating"
		o.mu.Unlock()
		if err := a.create(ctx); err != nil {
			return failure(err)
		}
		return status{State: "creating"}
	}
	if err != nil {
		return failure(err)
	}
	switch s.StackStatus {
	case "CREATE_IN_PROGRESS":
		return status{State: "creating"}
	case "CREATE_COMPLETE":
	default:
		return failure(errors.New(s.StackStatus))
	}
	d := &delivery{}
	var history []*delivery
	r, err := a.collect(ctx, s, &d.req, &history)
	if err != nil {
		return failure(err)
	}
	d.result = r
	out := status{}
	checked := time.Now().UTC()
	var primary []focusread.ServiceCost
	var prior []focusread.PriorConsole
	validate := func(x *delivery) (*delivery, error) {
		if x.result.State != focusread.Complete {
			return nil, nil
		}
		rows, err := focusread.Costs(ctx, x.req, x.result)
		if err != nil {
			return nil, invalidSnapshot
		}
		x.summary, err = checkpointOf(x, rows)
		if err != nil {
			return nil, invalidSnapshot
		}
		if a.billingWorkspace != "" && (x == d || x == history[0]) {
			binding := focusread.Handoff{Workspace: a.billingWorkspace, Connection: a.billingConnection, Account: a.account, Period: x.req.Period}
			if err := binding.Publish(filepath.Join(a.root, "private"), x.req, x.result); err != nil {
				return nil, errors.New("billing handoff")
			}
		}

		if a.console && x == d {
			primary = rows
		}
		if a.console && x != d {
			prior = append(prior, focusread.PriorConsole{Request: x.req, Result: x.result, Services: rows})
			out.history = append(out.history, monthEntry{x.req.Period, "received", &focusread.ConsoleCosts{Period: x.req.Period, Checked: checked, Revision: x.result.Revision, Rows: x.result.Rows, Services: rows}})
		}
		x.at = checked
		return x, nil
	}
	out.delivery, err = validate(d)
	if err != nil {
		return failure(err)
	}
	for i, x := range history {
		valid, e := validate(x)
		if e != nil && i == 0 && (!a.console || a.billingWorkspace != "") {
			return failure(e)
		}
		if valid == nil {
			state := "failed"
			if x.result.State == focusread.Awaiting {
				state = "waiting"
			}
			out.history = append(out.history, monthEntry{x.req.Period, state, nil})
		} else if i == 0 {
			out.previous = valid
			out.Previous = x.req.Period
		}
	}
	switch r.State {
	case focusread.Complete:
		if a.console {
			if e := focusread.PublishConsoleMonths(filepath.Join(a.root, "console"), "workspace", d.req, d.result, primary, checked, prior); e != nil {
				return failure(errors.New("console handoff"))
			}
		}
		out.State = "received"
		out.Rows = r.Rows
		out.Files = len(r.Files)
		out.Revision = r.Revision
	case focusread.Awaiting:
		out.State = "waiting"
	default:
		return failure(errors.New(string(r.State)))
	}
	return out
}
func (o *operator) run() {
	timer := time.NewTimer(0)
	for {
		deploy := false
		select {
		case deploy = <-o.wake:
		case <-timer.C:
			o.mu.Lock()
			if o.busy {
				o.mu.Unlock()
				continue
			}
			o.busy = true
			o.mu.Unlock()
		}
		ctx, cancel := context.WithTimeout(context.Background(), 45*time.Minute)
		result := o.check(ctx, deploy)
		cancel()
		result.Console = o.a.console
		result.When = time.Now().UTC().Format("2006-01-02 15:04:05 UTC")
		o.mu.Lock()
		o.last = result
		o.busy = false
		o.mu.Unlock()
		delay := 15 * time.Minute
		switch result.State {
		case "creating":
			delay = 10 * time.Second
		case "waiting":
			delay = 5 * time.Minute
		case "failed":
			delay = 2 * time.Minute
		case "ready":
			continue
		}
		timer.Reset(delay)
	}
}

func (o *operator) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Host != host {
		w.WriteHeader(403)
		return
	}
	w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; frame-ancestors 'none'; form-action 'self'; base-uri 'none'")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "same-origin")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if r.URL.Path == "/api/owner/connection" || r.URL.Path == "/api/owner/months" {
		o.connectionStatus(w, r)
		return
	}
	if r.URL.Path == "/available" && r.Method == "GET" {
		w.Header().Set("Access-Control-Allow-Origin", "http://127.0.0.1:5200")
		w.WriteHeader(204)
		return
	}
	lang := r.URL.Query().Get("lang")
	if lang != "ar" && lang != "en" {
		lang = "ko"
	}
	if r.URL.Path == "/clouds" && r.Method == "GET" {
		o.renderClouds(w, lang)
		return
	}
	if o.a.account == "" {
		if r.URL.Path == "/" && r.Method == "GET" {
			http.Redirect(w, r, "/clouds?lang="+lang, 303)
		} else {
			http.NotFound(w, r)
		}
		return
	}
	if r.URL.Path == "/review" || r.URL.Path == "/costs" {
		o.costView(w, r, lang)
		return
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	switch {
	case r.URL.Path == "/" && r.Method == "GET":
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		if o.busy || o.last.State == "creating" || o.last.State == "" {
			w.Header().Set("Refresh", "5")
		} else if o.last.State != "ready" {
			w.Header().Set("Refresh", "60")
		}
		render(w, lang, o.a.account, o.last, o.busy, o.allowed, o.viewing)
	case r.Method == "POST" && (r.URL.Path == "/deploy" || r.URL.Path == "/check"):
		if r.Header.Get("Origin") != "http://"+host || r.Header.Get("Sec-Fetch-Site") != "same-origin" || r.Header.Get("Sec-Fetch-User") != "?1" {
			w.WriteHeader(403)
			return
		}
		deploy := r.URL.Path == "/deploy"
		if o.busy || deploy && (!o.allowed || o.last.State != "ready") {
			w.WriteHeader(409)
			return
		}
		if deploy {
			o.allowed = false
		}
		o.busy = true
		o.wake <- deploy
		http.Redirect(w, r, "/?lang="+lang, http.StatusSeeOther)
	default:
		http.NotFound(w, r)
	}
}

func main() {
	if len(os.Args) > 1 && os.Args[1] == "workspace" {
		runWorkspace(os.Args[2:])
		return
	}
	a := agent{}
	flag.StringVar(&a.profile, "profile", "", "AWS CLI profile for the target IAM user")
	flag.StringVar(&a.account, "account", "", "Expected AWS account ID")
	create := flag.Bool("allow-create", false, "Enable one operator-initiated stack creation on loopback")
	validate := flag.Bool("validate", false, "Check the template without deploying")
	view := flag.Bool("view-costs", false, "Allow terminal-confirmed one-time cost views")
	flag.StringVar(&a.billingWorkspace, "billing-workspace", "", "Approved internal AWS workspace")
	flag.StringVar(&a.billingConnection, "billing-connection", "", "Registered AWS connection in this workspace")
	syncList := flag.String("sync", "", "Hourly existing FOCUS exports: azure,gcp,oci")
	flag.BoolVar(&a.console, "console", false, "Publish verified monthly costs to the private local console")
	flag.StringVar(&a.consoleMonths, "console-months", "", "Additional past AWS console months (YYYY-MM, comma-separated)")
	flag.Parse()
	if a.consoleMonths != "" && (!a.console || priorMonths(time.Now(), a.consoleMonths) == nil) {
		fmt.Fprintln(os.Stderr, "Invalid console months")
		os.Exit(1)
	}
	seen := map[string]bool{}
	if *syncList != "" {
		for _, p := range strings.Split(*syncList, ",") {
			if (p != "azure" && p != "gcp" && p != "oci") || seen[p] {
				fmt.Fprintln(os.Stderr, "Invalid sync list")
				os.Exit(1)
			}
			seen[p] = true
		}
	}
	if a.account == "" && (*syncList == "" || a.console || *view || *create || *validate || a.billingWorkspace != "" || a.billingConnection != "") {
		fmt.Fprintln(os.Stderr, "AWS account required")
		os.Exit(1)
	}
	if a.billingWorkspace != "" || a.billingConnection != "" {
		if *create || focusread.CheckID("workspace", a.billingWorkspace) != nil || focusread.CheckID("connection", a.billingConnection) != nil || a.billingWorkspace == "sample-workspace" {
			fmt.Fprintln(os.Stderr, "Provide an approved workspace and connection")
			os.Exit(1)
		}
	}
	if *create && *view {
		fmt.Fprintln(os.Stderr, "Choose deployment or cost viewing")
		os.Exit(1)
	}
	if err := a.init(context.Background()); err != nil {
		fmt.Fprintln(os.Stderr, "AWS startup failed", err)
		os.Exit(1)
	}
	if *create || *view {
		stat, err := os.Stdin.Stat()
		if err != nil || stat.Mode()&os.ModeCharDevice == 0 {
			fmt.Fprintln(os.Stderr, "Operator terminal required")
			os.Exit(1)
		}
	}
	if *validate {
		if err := a.call(context.Background(), "cloudformation", "validate-template", object{"TemplateBody": a.template()}, nil); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		fmt.Println("Template validated")
		return
	}
	o := &operator{viewing: *view, a: &a, allowed: *create, wake: make(chan bool, 1)}
	server := http.Server{Addr: host, Handler: o, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second, WriteTimeout: 90 * time.Second, MaxHeaderBytes: 8192}
	ln, err := net.Listen("tcp", host)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	o.enableClouds(*syncList, invoke)
	if *view {
		go o.readApprovals(os.Stdin)
	}
	if a.account != "" {
		go o.run()
	}
	fmt.Println("Hybrid Billing FOCUS http://" + host)
	if err := server.Serve(ln); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
