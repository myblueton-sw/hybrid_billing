package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/url"
	"os"
	"time"
)

const (
	defaultAPI     = "http://127.0.0.1:8820"
	defaultFixture = "tests/fixtures/focus/demo-1.2-2027-01.csv"
	maxFixture     = 4 << 20
)

var consoleOrigins = []string{"http://127.0.0.1:8831", "http://127.0.0.1:5173", "http://localhost:5173", "http://127.0.0.1:4173", "http://localhost:4173", "http://localhost:8831"}

var errAlreadyLoaded = errors.New("already loaded")

func main() {
	if err := run(os.Args[1:], os.Stdout, time.Now); err != nil {
		fmt.Fprintln(os.Stderr, "hb-demo-load:", err)
		os.Exit(1)
	}
}

func loopbackURL(raw string) (*url.URL, error) {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "http" || u.Host == "" || u.User != nil || (u.Path != "" && u.Path != "/") || u.RawQuery != "" || u.Fragment != "" {
		return nil, fmt.Errorf("%q must be an http URL with only a loopback host and port", raw)
	}
	host := u.Hostname()
	if host != "localhost" {
		ip := net.ParseIP(host)
		if ip == nil || !ip.IsLoopback() {
			return nil, fmt.Errorf("%q is not a loopback address; the loader only drives a local demo start", raw)
		}
	}
	return u, nil
}

func run(args []string, out io.Writer, now func() time.Time) error {
	fs := flag.NewFlagSet("hb-demo-load", flag.ContinueOnError)
	fs.SetOutput(out)
	apiFlag := fs.String("api", defaultAPI, "loopback address of a running hb-api started with the sample seed")
	fixtureFlag := fs.String("fixture", defaultFixture, "FOCUS 1.2 CSV for one account, one currency and one billing month")
	originFlag := fs.String("origin", "", "console origin the API allows; empty tries the loopback console origins in turn")
	approveFlag := fs.Bool("approve", false, "approve the charge as admin, so the pre-issuance preview opens; without it the charge waits in the approval inbox")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 0 {
		return fmt.Errorf("unexpected argument %q", fs.Arg(0))
	}
	base, err := loopbackURL(*apiFlag)
	if err != nil {
		return err
	}
	origins := consoleOrigins
	if *originFlag != "" {
		if _, err := loopbackURL(*originFlag); err != nil {
			return err
		}
		origins = []string{*originFlag}
	}
	raw, err := readFixture(*fixtureFlag)
	if err != nil {
		return err
	}
	fx, err := parseFixture(raw)
	if err != nil {
		return err
	}
	today := now().UTC().Truncate(24 * time.Hour)
	if !fx.period.After(today) {
		return fmt.Errorf("the fixture period %s must start after today (%s UTC), because pricing starts after the current day; shift every date in a copy of the fixture to a later month", fx.label(), today.Format(time.DateOnly))
	}
	l, err := connect(newAPI(base), origins, fx, today, *approveFlag, out)
	if err != nil {
		return err
	}
	if err := l.load(); err != nil {
		if errors.Is(err, errAlreadyLoaded) {
			return nil
		}
		return err
	}
	return nil
}

func readFixture(path string) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("the fixture: %w (run from the repository root or pass -fixture)", err)
	}
	defer f.Close()
	raw, err := io.ReadAll(io.LimitReader(f, maxFixture+1))
	if err != nil {
		return nil, err
	}
	if len(raw) > maxFixture {
		return nil, errors.New("the fixture is larger than 4 MiB")
	}
	return raw, nil
}
