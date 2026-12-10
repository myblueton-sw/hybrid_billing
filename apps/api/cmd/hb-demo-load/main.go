package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/myblueton-sw/hybrid_billing/apps/api/demoload"
)

const defaultAPI = "http://127.0.0.1:8820"

func main() {
	if err := run(os.Args[1:], os.Stdout, time.Sleep); err != nil {
		fmt.Fprintln(os.Stderr, "hb-demo-load:", err)
		os.Exit(1)
	}
}

func run(args []string, out io.Writer, pause func(time.Duration)) error {
	fs := flag.NewFlagSet("hb-demo-load", flag.ContinueOnError)
	fs.SetOutput(out)
	apiFlag := fs.String("api", defaultAPI, "loopback address of a running hb-api started with the sample seed; the API itself runs the demo load, as the console button does")
	originFlag := fs.String("origin", "", "console origin the API allows; empty tries the loopback console origins in turn")
	approveFlag := fs.Bool("approve", false, "after the load, approve the north customer's charge request as admin, so its pre-issuance preview opens; the other requests stay in the approval inbox")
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
	return demoload.Remote(demoload.RemoteOptions{Base: base, Origins: origins, Approve: *approveFlag, Pause: pause, Step: func(status, text string) {
		fmt.Fprintf(out, "%-4s %s\n", status, text)
	}})
}
