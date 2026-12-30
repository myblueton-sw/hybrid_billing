package erpconnect

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"encoding/pem"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

type other struct{}

func (other) Check(context.Context, Scope) error { return nil }

func TestProviders(t *testing.T) {
	s := Scope{"ws", "seller", "billing", "other", "USD", 1, 2, 3, 4}
	r := Registry{"other": other{}}
	if _, err := r.Connect(t.Context(), s); err != nil {
		t.Fatal(err)
	}
	s.Provider = "missing"
	if _, err := r.Connect(t.Context(), s); err == nil {
		t.Fatal("fallback")
	}
	s.Provider = "other"
	s.Entity = ""
	if _, err := r.Connect(t.Context(), s); err == nil {
		t.Fatal("invalid scope")
	}
}

func TestOdooConnect(t *testing.T) {
	key := rand.Text()
	var count atomic.Int32
	s := Scope{"ws", "seller", "billing", "odoo19", "USD", 1, 2, 3, 4}
	sub := Submission{s, Invoice{"ref", "2026-12-01", "10.00", "1.00", "11.00", nil}}
	ts := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/json/2/hb.receipt/hb_exchange" || r.Method != "POST" || r.Header.Get("Authorization") != "Bearer "+key || r.Header.Get("X-Odoo-Database") != "sample" {
			t.Error("invalid transport")
			return
		}
		var call struct {
			Scope     Scope
			Operation string
			Invoice   Invoice
		}
		if json.NewDecoder(r.Body).Decode(&call) != nil || call.Scope != s {
			t.Error("scope")
			return
		}
		switch call.Operation {
		case "check":
			json.NewEncoder(w).Encode(Result{State: "mapping_checked"})
		case "submit":
			if count.Add(1) > 1 {
				http.Redirect(w, r, "/unexpected", 307)
				return
			}
			json.NewEncoder(w).Encode(map[string]any{"Key": "ref", "ID": 42, "State": "draft", "Currency": "USD", "Net": "10.00", "Tax": "1.00", "Gross": "11.00"})
		case "status":
			if call.Invoice.Key == "mismatch" {
				json.NewEncoder(w).Encode(map[string]any{"Key": "mismatch", "ID": 42, "State": "draft", "Currency": "USD", "Net": "10.00", "Tax": "1.01", "Gross": "11.01"})
				return
			}
			json.NewEncoder(w).Encode(map[string]any{"Key": "ref", "ID": 42, "State": "posted", "Number": "inv-1", "Currency": "USD", "Net": "10.00", "Tax": "1.00", "Gross": "11.00"})
		default:
			t.Error("unexpected operation")
		}
	}))
	defer ts.Close()
	registry, err := WithPrivateCA(ts.URL, "sample", key, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: ts.Certificate().Raw}))
	if err != nil {
		t.Fatal(err)
	}
	if res, err := registry.Exchange(t.Context(), sub, "submit"); err != nil || res.State != "draft" {
		t.Fatal(res, err)
	}
	if _, err := registry.Exchange(t.Context(), sub, "submit"); err != ErrUnknown || count.Load() != 2 {
		t.Fatal(err)
	}
	if res, err := registry.Exchange(t.Context(), sub, "status"); err != nil || res.Number != "inv-1" {
		t.Fatal(res, err)
	}
	if _, err := registry.Exchange(t.Context(), sub, "post"); err == nil {
		t.Fatal("automatic posting")
	}
	bad := sub
	bad.Invoice.Key = "mismatch"
	if _, err := registry.Exchange(t.Context(), bad, "status"); err != ErrUnknown {
		t.Fatal("readback mismatch", err)
	}
	sub.Invoice.Tax = "3.00"
	if _, err := registry.Exchange(t.Context(), sub, "submit"); err == nil || count.Load() != 2 {
		t.Fatal("bad total")
	}
	if _, err := Installed("http://localhost", "sample", key).Connect(t.Context(), s); err == nil {
		t.Fatal("unencrypted")
	}
}

func TestRegionalLines(t *testing.T) {
	v := Invoice{Net: "14.28", Tax: "0.72", Gross: "15.00", Lines: []InvoiceLine{{"7.14", "0.36", "7.50"}, {"7.14", "0.36", "7.50"}}}
	if !validLines(v) {
		t.Fatal("line rounding")
	}
	for _, lines := range [][]InvoiceLine{{}, {{"14.28", "0.71", "14.99"}}, {{"14.28", "0.72", "15.01"}}, {{"0", "0", "0"}}, make([]InvoiceLine, 101)} {
		v.Lines = lines
		if validLines(v) {
			t.Fatal("invalid lines")
		}
	}
}
