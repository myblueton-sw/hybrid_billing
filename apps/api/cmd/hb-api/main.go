package main

import (
	"context"
	"crypto/tls"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/myblueton-sw/hybrid_billing/apps/api/server"
	"github.com/myblueton-sw/hybrid_billing/modules/decisionledger"
)

type origins []string

func (o *origins) String() string { return strings.Join(*o, ",") }

func (o *origins) Set(v string) error {
	*o = append(*o, v)
	return nil
}

func run(args []string, stop <-chan os.Signal) error {
	fs := flag.NewFlagSet("hb-api", flag.ContinueOnError)
	listen := fs.String("listen", "127.0.0.1:8820", "loopback address")
	data := fs.String("data", ".hb-api", "data directory")
	licenseInstallation := fs.String("license-installation", "", "stable product installation identifier; initialization requires an authenticated administrator; no time authority is configured by this flag")
	costAccount := fs.String("aws-cost-account", "", "Local verified AWS account for the private console administrator")
	evidenceDir := fs.String("invoice-evidence-dir", "", "private approved tax input directory for a fresh non-persistent sample workspace")
	sampleCurrency := fs.String("sample-invoice-currency", "", "currency for the isolated sample invoice contract")
	unattended := fs.Bool("unattended-invoices", false, "enable independently confirmed monthly system issuance policies")
	planDir := fs.String("invoice-plan-dir", "", "private monthly policies and permanent period claims")
	scheduleInvoices := fs.Bool("invoice-scheduler", false, "enable session-bound scheduling of approved self invoices")
	demoOdoo := fs.String("demo-odoo-month", "", "enable one synthetic invoice for the previous month in the local Korean Odoo lab")
	issuance := fs.Bool("demo-issuance", false, "enable scoped sample invoice workflow")
	signup := fs.Bool("local-signup", false, "allow first account signup on a trusted local machine with a new private data directory")
	seed := fs.String("seed", server.SeedSample, "sample or none")
	publication := fs.String("portal-publication", "", "trusted ERP customer release file outside the public web root, @sample for replay, or @sample-reissues for synthetic releases in the demo data directory")
	replay := fs.String("focus-replay", "", "pinned FOCUS 1.0 summary for sample workspaces only")
	schedulePython := fs.String("focus-python", "", "absolute Python path for scheduled FOCUS jobs")
	scheduleScript := fs.String("focus-schedule", "", "absolute path to tools/focus_schedule.py")
	var focus server.FocusSettings
	fs.StringVar(&focus.Secrets, "focus-secrets-dir", "", "owner-only directory outside the repository and outside --data holding focus-read connection files; with focus-downloads-dir and focus-source-dir it turns on the FOCUS export reader job; a sample start with none of the three derives owner-only <data>-focus/secrets, downloads and source for the demo loader")
	fs.StringVar(&focus.Downloads, "focus-downloads-dir", "", "owner-only directory outside the repository and outside --data that receives FOCUS export deliveries")
	fs.StringVar(&focus.Source, "focus-source-dir", "", "required with the reader job: read exports from this local copy laid out as the bucket; the job has no S3 transport until egress approval exists")
	scanner := fs.String("intake-scanner", "", "antivirus for source files: none, or synthetic with seed sample only; empty means synthetic for seed sample and none otherwise, and none refuses every source file")
	var catalogFile catalogFileFlag
	fs.Var(&catalogFile, "service-catalog", "optional nonsecret service audience/scope catalog file; at most 1 MiB; supplied once")
	var list, readers origins
	fs.Var(&list, "console-origin", "allowed console origin")
	fs.Var(&readers, "reader", "reader path=http://127.0.0.1:port, repeatable; an unlisted reader path is answered natively or not at all")
	inbound := inboundFlags(fs)
	access, given := accessFlags(fs)
	org, orgGiven := orgFlags(fs)
	licenses, licensesGiven := pluginFlags(fs)
	if err := fs.Parse(args); err != nil {
		return err
	}
	given()
	orgGiven()
	licensesGiven()
	if !server.Loopback(*listen) {
		return errors.New("listen address must be loopback")
	}
	if *signup && inbound.enabled() {
		return errors.New("local signup does not allow an inbound connector listener")
	}
	if err := inbound.check(); err != nil {
		return err
	}
	log := slog.New(slog.NewJSONHandler(os.Stderr, nil))
	var routes map[string]string
	if len(readers) > 0 {
		routes = map[string]string{}
		for _, r := range readers {
			path, target, ok := strings.Cut(r, "=")
			if !ok {
				return errors.New("reader must be path=url")
			}
			routes[path] = target
		}
	}
	catalog, err := catalogFile.load()
	if err != nil {
		return err
	}
	if *sampleCurrency != "" && *evidenceDir == "" {
		return errors.New("sample-invoice-currency requires invoice-evidence-dir")
	}
	if *evidenceDir != "" {
		entries, err := os.ReadDir(*data)
		if err != nil && !os.IsNotExist(err) || len(entries) > 0 {
			return errors.New("invoice evidence mode requires a fresh data directory")
		}
	}
	s, err := server.New(server.Config{LocalSignup: *signup, DemoOdooMonth: *demoOdoo, UnattendedInvoices: *unattended, InvoicePlanDir: *planDir, InvoiceEvidenceDir: *evidenceDir, SampleInvoiceCurrency: *sampleCurrency, InvoiceScheduler: *scheduleInvoices, DemoIssuance: *issuance, SchedulePython: *schedulePython, ScheduleScript: *scheduleScript, AWSCostAccount: *costAccount, PersistDemo: *seed == server.SeedSample && *evidenceDir == "", PortalPublication: *publication, ReplayPath: *replay, Origins: list, Data: *data, Seed: *seed, Log: log, Readers: routes, Access: *access, Org: *org, Plugins: *licenses, ServiceCatalog: catalog, License: server.LicenseSettings{Installation: *licenseInstallation}, IntakeScanner: *scanner, Focus: focus, ReconcileSample: *seed == server.SeedSample && *evidenceDir == "", DemoGrants: *seed == server.SeedSample})
	if err != nil {
		return err
	}
	defer s.Close()
	ln, err := net.Listen("tcp", *listen)
	if err != nil {
		return err
	}
	defer ln.Close()
	if err := s.Bind(ln.Addr()); err != nil {
		return err
	}
	if err := s.Start(); err != nil {
		return err
	}
	srv := &http.Server{Handler: s.Handler(), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, WriteTimeout: 30 * time.Second,
		IdleTimeout: 60 * time.Second, MaxHeaderBytes: server.MaxHeaderBytes, ErrorLog: slog.NewLogLogger(log.Handler(), slog.LevelError)}
	errs := make(chan error, 2)
	go func() { errs <- srv.Serve(ln) }()
	sources, err := inbound.serve(s, log, errs)
	if err != nil {
		return err
	}
	if sources != nil {
		defer sources.Close()
	}
	log.Info("listening", "address", ln.Addr().String(), "seed", *seed)
	select {
	case err := <-errs:
		return err
	case <-stop:
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		return srv.Shutdown(ctx)
	}
}

func accessFlags(fs *flag.FlagSet) (*server.AccessSettings, func()) {
	access := server.DefaultAccessSettings()
	byFlag := map[string]server.AccessSetting{}
	for _, setting := range server.AllAccessSettingList() {
		byFlag[setting.Flag] = setting
		numberFlag(fs, setting.Flag, setting.Name, setting.Unit, setting.Min, setting.Max, setting.Default, server.SettingNote(setting.Name), func(n int) { setting.Set(&access, n) })
	}
	fs.Func("clock-base", "one-time: ledger or wall; accepted only when the decision ledger's latest time is beyond the clock skew tolerance, or when its latest clock base choice cannot be verified", func(raw string) error {
		if raw != server.ClockBaseLedger && raw != server.ClockBaseWall {
			return fmt.Errorf("clock-base must be %s or %s", server.ClockBaseLedger, server.ClockBaseWall)
		}
		access.ClockBase = raw
		return nil
	})
	fs.Func("job-unknown-display", "job_unknown_display: always or when_idle (default always); always shows a job as waiting with outcome_unknown while any task outcome is unknown", func(raw string) error {
		if raw != server.JobUnknownAlways && raw != server.JobUnknownWhenIdle {
			return fmt.Errorf("job-unknown-display must be %s or %s", server.JobUnknownAlways, server.JobUnknownWhenIdle)
		}
		access.JobUnknownDisplay = raw
		access.Given["job_unknown_display"] = true
		return nil
	})
	fs.Func("connector-subject-key", "connector_subject_key: source or connection (default source); connection keeps the collections of two connections to one source apart", func(raw string) error {
		if raw != server.ConnectorKeySource && raw != server.ConnectorKeyConnection {
			return fmt.Errorf("connector-subject-key must be %s or %s", server.ConnectorKeySource, server.ConnectorKeyConnection)
		}
		access.ConnectorSubjectKey = raw
		access.Given["connector_subject_key"] = true
		return nil
	})
	fs.Func("fx-offset-minutes", "fx_offset_minutes: the FX calendar offset in minutes, -720 to 840 (default 0, UTC); a change is journaled in the FX journal", func(raw string) error {
		n, err := strconv.Atoi(raw)
		if err != nil || strconv.Itoa(n) != raw || n < -720 || n > 840 {
			return errors.New("fx-offset-minutes must be a whole number from -720 to 840")
		}
		access.FXOffsetMinutes = n
		access.Given["fx_offset_minutes"] = true
		return nil
	})
	fs.Func("fx-provider", "fx_provider: off or synthetic (default off); synthetic fetches the planned pairs from the built-in simulator every fx_fetch_interval_minutes and never leaves the process", func(raw string) error {
		if raw != server.FXProviderOff && raw != server.FXProviderSynthetic {
			return fmt.Errorf("fx-provider must be %s or %s", server.FXProviderOff, server.FXProviderSynthetic)
		}
		access.FXProvider = raw
		access.Given["fx_provider"] = true
		return nil
	})
	fs.Func("fx-currency-quanta", "fx_currency_quanta: comma-separated CUR:quantum entries, quantum 1, 0.1, 0.01, 0.001 or 0.0001 (default "+server.FXDefaultQuanta+"); a change is journaled in the FX journal and marks the snapshots of a changed currency", func(raw string) error {
		access.FXCurrencyQuanta = raw
		access.Given["fx_currency_quanta"] = true
		return nil
	})
	fs.Func("fx-books-currency", "fx_books_currency: the books currency of ERP posting intents, empty (default) for off or a currency in fx_currency_quanta; fx.posting_record is refused while it is empty", func(raw string) error {
		access.FXBooksCurrency = raw
		access.Given["fx_books_currency"] = true
		return nil
	})
	fs.Func("rating-types", "rating_types: comma-separated rating rule types a new pricing proposal may use (default "+server.PricingDefaultTypes()+"); recorded in the pricing journal settings", func(raw string) error {
		access.RatingTypes = raw
		access.Given["rating_types"] = true
		return nil
	})
	fs.Func("evidence-required-roles", "evidence_required_roles: comma-separated evidence kinds every new bundle must contain (default "+access.EvidenceRequiredRoles+")", func(raw string) error {
		access.EvidenceRequiredRoles = raw
		access.Given["evidence_required_roles"] = true
		return nil
	})
	fs.Func("evidence-confirm-open-gaps", "evidence_confirm_open_gaps: bind or refuse (default bind); refuse blocks a charge approval while an evidence gap of its customer and period is open, permanently when the gap can never close", func(raw string) error {
		access.EvidenceOpenGaps = raw
		access.Given["evidence_confirm_open_gaps"] = true
		return nil
	})
	fs.Func("evidence-hold-copy", "evidence_hold_copy: copy or report (default copy); copy makes product copies of remote-only items when a hold is placed", func(raw string) error {
		access.EvidenceHoldCopy = raw
		access.Given["evidence_hold_copy"] = true
		return nil
	})
	fs.Func("accept-access-history-shortening", "one-time: apply a shorter access_history_days; the value must equal the new access_history_days", func(raw string) error {
		n, ok := settingNumber(raw)
		if !ok || n < 1 {
			return errors.New("accept-access-history-shortening must be a whole number of days")
		}
		access.AcceptShortening = n
		return nil
	})
	fs.StringVar(&access.AcceptHistoryClock, "accept-access-history-clock", "", "one-time: accept the server time logged when access history deletion was deferred after a clock jump (RFC 3339)")
	fs.StringVar(&access.ReleaseMarker, "release-access-history-marker", "", "one-time: release one held access history marker from an earlier run, with release-access-history-reason")
	fs.StringVar(&access.ReleaseReason, "release-access-history-reason", "", "one-time: the reason recorded for release-access-history-marker")
	fs.BoolVar(&access.AcceptNewLedger, "accept-new-decision-ledger", false, "one-time: keep the isolated decision ledger under a new name and start a new one")
	fs.BoolVar(&access.AcceptTrustReset, "accept-trust-reset", false, "one-time, with accept-new-decision-ledger: the replaced ledger has no carryable trust record; the installation default sign-in rules become active")
	fs.StringVar(&access.CarryTrustFrom, "carry-trust-from", "", "one-time, with accept-new-decision-ledger: carry the latest trust record of the replaced ledger with this genesis ledger ID")
	fs.Func("trust-generation", "one-time, with accept-new-decision-ledger when the marker and the ledger are both unusable: the new ledger generation, above every retained one and below 4294967295", func(raw string) error {
		n, err := strconv.ParseUint(raw, 10, 64)
		if err != nil || strconv.FormatUint(n, 10) != raw || n == 0 || n >= decisionledger.MaxGeneration {
			return fmt.Errorf("trust-generation must be a whole number from 1 to %d", uint64(decisionledger.MaxGeneration)-1)
		}
		access.TrustGeneration = n
		return nil
	})
	return &access, func() {
		fs.Visit(func(f *flag.Flag) {
			if setting, ok := byFlag[f.Name]; ok {
				access.Given[setting.Name] = true
			}
		})
	}
}

func orgFlags(fs *flag.FlagSet) (*server.OrgSettings, func()) {
	org := server.DefaultOrgSettings()
	byFlag := map[string]server.OrgSetting{}
	for _, setting := range server.OrgSettingList() {
		byFlag[setting.Flag] = setting
		numberFlag(fs, setting.Flag, setting.Name, setting.Unit, setting.Min, setting.Max, setting.Default, server.SettingNote(setting.Name), func(n int) { setting.Set(&org, n) })
	}
	return &org, func() {
		fs.Visit(func(f *flag.Flag) {
			if setting, ok := byFlag[f.Name]; ok {
				org.Given[setting.Name] = true
			}
		})
	}
}

func pluginFlags(fs *flag.FlagSet) (*server.PluginSettings, func()) {
	p := &server.PluginSettings{}
	fs.Func("plugin-licenses", "permitted plugin licenses, comma-separated SPDX identifiers or LicenseRef- identifiers without spaces; empty permits none (default "+
		strings.Join(server.DefaultPluginLicenses(), ",")+")", func(raw string) error {
		p.Raw = raw
		p.Uses++
		return nil
	})
	return p, func() {
		fs.Visit(func(f *flag.Flag) {
			if f.Name == "plugin-licenses" {
				p.Given = true
			}
		})
	}
}

func numberFlag(fs *flag.FlagSet, name, setting, unit string, low, high, initial int, note string, set func(int)) {
	fs.Func(name, fmt.Sprintf("%s in %s, %d to %d (default %d)%s", setting, unit, low, high, initial, note), func(raw string) error {
		n, ok := settingNumber(raw)
		if !ok {
			return fmt.Errorf("%s must be a whole number without sign or leading zero", name)
		}
		set(n)
		return nil
	})
}

func settingNumber(raw string) (int, bool) {
	if raw == "" || len(raw) > 8 || (len(raw) > 1 && raw[0] == '0') || strings.TrimLeft(raw, "0123456789") != "" {
		return 0, false
	}
	n, err := strconv.Atoi(raw)
	return n, err == nil
}

func main() {
	if len(os.Args) > 1 && os.Args[1] == "focus-read" {
		os.Exit(focusReadMain(os.Args[2:], os.Stdout, os.Stderr))
	}
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	if err := run(os.Args[1:], stop); err != nil && !errors.Is(err, http.ErrServerClosed) {
		fmt.Fprintln(os.Stderr, "hb-api:", err)
		os.Exit(1)
	}
}

type inboundSettings struct {
	address, certificate, key, clientCA string
}

func inboundFlags(fs *flag.FlagSet) *inboundSettings {
	in := &inboundSettings{}
	fs.StringVar(&in.address, "connector-inbound-address", "", "address of the source push listener; it starts only when this, connector-tls-cert, connector-tls-key and connector-client-ca are all set")
	fs.StringVar(&in.certificate, "connector-tls-cert", "", "PEM server certificate of the source push listener")
	fs.StringVar(&in.key, "connector-tls-key", "", "PEM server key of the source push listener")
	fs.StringVar(&in.clientCA, "connector-client-ca", "", "PEM client certificate authorities whose certificates the source push listener requires and verifies")
	return in
}

func (in *inboundSettings) enabled() bool { return in.address != "" }

func (in *inboundSettings) check() error {
	set := 0
	for _, value := range []string{in.address, in.certificate, in.key, in.clientCA} {
		if value != "" {
			set++
		}
	}
	if set != 0 && set != 4 {
		return errors.New("connector-inbound-address, connector-tls-cert, connector-tls-key and connector-client-ca must be set together")
	}
	if set == 4 {
		_, err := server.SourceTLSConfig(in.certificate, in.key, in.clientCA)
		return err
	}
	return nil
}

func (in *inboundSettings) serve(s *server.Server, log *slog.Logger, errs chan<- error) (*http.Server, error) {
	if !in.enabled() {
		return nil, nil
	}
	config, err := server.SourceTLSConfig(in.certificate, in.key, in.clientCA)
	if err != nil {
		return nil, err
	}
	ln, err := net.Listen("tcp", in.address)
	if err != nil {
		return nil, err
	}
	sources := &http.Server{Handler: s.SourceHandler(), TLSConfig: config, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 30 * time.Second, WriteTimeout: 30 * time.Second,
		IdleTimeout: 60 * time.Second, MaxHeaderBytes: server.MaxHeaderBytes, ErrorLog: slog.NewLogLogger(log.Handler(), slog.LevelError)}
	go func() { errs <- sources.Serve(tls.NewListener(ln, config)) }()
	log.Info("source push listening", "address", ln.Addr().String())
	return sources, nil
}
