package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/myblueton-sw/hybrid_billing/apps/api/internal/erpconnect"
)

func run(args []string, input io.Reader, out io.Writer) error {
	providers := erpconnect.Installed(os.Getenv("HB_ODOO_ORIGIN"), os.Getenv("HB_ODOO_DATABASE"), os.Getenv("HB_ODOO_TOKEN"))
	if len(args) == 1 && args[0] == "list" {
		return json.NewEncoder(out).Encode(providers.Providers())
	}
	if len(args) != 1 || args[0] != "check" && args[0] != "submit" && args[0] != "status" {
		return erpconnect.ErrCheck
	}
	if path := os.Getenv("HB_ODOO_CA"); path != "" {
		pem, err := os.ReadFile(path)
		if err != nil {
			return erpconnect.ErrCheck
		}
		providers, err = erpconnect.WithPrivateCA(os.Getenv("HB_ODOO_ORIGIN"), os.Getenv("HB_ODOO_DATABASE"), os.Getenv("HB_ODOO_TOKEN"), pem)
		if err != nil {
			return err
		}
	}
	raw, err := io.ReadAll(io.LimitReader(input, 16385))
	var sub erpconnect.Submission
	var s any = &sub
	if args[0] == "check" {
		s = &sub.Scope
	}
	if err != nil || len(raw) > 16384 || json.Unmarshal(raw, s) != nil {
		return erpconnect.ErrCheck
	}
	canonical, err := json.Marshal(s)
	var compact bytes.Buffer
	if err != nil || json.Compact(&compact, raw) != nil || !bytes.Equal(canonical, compact.Bytes()) {
		return erpconnect.ErrCheck
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if args[0] != "check" {
		result, err := providers.Exchange(ctx, sub, args[0])
		if err != nil {
			return err
		}
		return json.NewEncoder(out).Encode(result)
	}
	result, err := providers.Connect(ctx, sub.Scope)
	if err != nil {
		return err
	}
	return json.NewEncoder(out).Encode(result)
}
func main() {
	if err := run(os.Args[1:], os.Stdin, os.Stdout); err != nil {
		if err == erpconnect.ErrUnknown {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(2)
		}
		fmt.Fprintln(os.Stderr, "ERP check unavailable. Use list or supply a valid scope to check.")
		os.Exit(1)
	}
}
