package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/myblueton-sw/hybrid_billing/apps/api/demoload"
)

const (
	defaultAPI = "http://127.0.0.1:8820"
	maxFixture = 4 << 20
)

func main() {
	if err := run(os.Args[1:], os.Stdout, time.Now); err != nil {
		fmt.Fprintln(os.Stderr, "hb-demo-load:", err)
		os.Exit(1)
	}
}

func run(args []string, out io.Writer, now func() time.Time) error {
	fs := flag.NewFlagSet("hb-demo-load", flag.ContinueOnError)
	fs.SetOutput(out)
	apiFlag := fs.String("api", defaultAPI, "loopback address of a running hb-api started with the sample seed")
	fixtureFlag := fs.String("fixture", "", "FOCUS 1.2 CSV for one account, one currency and one billing month; empty uses the built-in January 2027 demo file")
	originFlag := fs.String("origin", "", "console origin the API allows; empty tries the loopback console origins in turn")
	approveFlag := fs.Bool("approve", false, "approve the charge as admin, so the pre-issuance preview opens; without it the charge waits in the approval inbox")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 0 {
		return fmt.Errorf("unexpected argument %q", fs.Arg(0))
	}
	base, err := demoload.LoopbackURL(*apiFlag)
	if err != nil {
		return err
	}
	origins := demoload.ConsoleOrigins
	if *originFlag != "" {
		if _, err := demoload.LoopbackURL(*originFlag); err != nil {
			return err
		}
		origins = []string{*originFlag}
	}
	var raw []byte
	if *fixtureFlag != "" {
		if raw, err = readFixture(*fixtureFlag); err != nil {
			return err
		}
	}
	err = demoload.Run(demoload.Options{Base: base, Origins: origins, Fixture: raw, Today: now(), Approve: *approveFlag, Step: func(status, text string) {
		fmt.Fprintf(out, "%-4s %s\n", status, text)
	}})
	if errors.Is(err, demoload.ErrAlreadyLoaded) {
		return nil
	}
	return err
}

func readFixture(path string) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("the fixture: %w", err)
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
