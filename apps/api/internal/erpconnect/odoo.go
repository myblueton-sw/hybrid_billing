package erpconnect

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

type odoo struct {
	origin, database, token string
	client                  http.Client
}

func Installed(origin, database, token string) Registry {
	return Registry{"odoo19": &odoo{origin, database, token, http.Client{Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}}
}

func (o *odoo) exchange(ctx context.Context, s Scope, operation string, invoice Invoice) (Result, error) {
	return o.call(ctx, s, operation, invoice, nil)
}
func (r Registry) CheckMode(ctx context.Context, s Scope, perLine bool, rate int64) error {
	o, ok := r[s.Provider].(*odoo)
	if !ok {
		return ErrCheck
	}
	result, e := o.call(ctx, s, "check", Invoice{}, &mappingMode{perLine, rate})
	if e != nil || result != (Result{State: "mapping_checked"}) {
		return ErrCheck
	}
	return nil
}

type mappingMode struct {
	perLine bool
	rate    int64
}

func (o *odoo) call(ctx context.Context, s Scope, operation string, invoice Invoice, mode *mappingMode) (Result, error) {
	u, err := url.Parse(o.origin)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || o.origin != "https://"+u.Host || u.User != nil || !identifier.MatchString(o.database) || o.token == "" || strings.ContainsAny(o.token, " \r\n\t") {
		return Result{}, ErrCheck
	}
	body, err := json.Marshal(map[string]any{"context": map[string]any{"allowed_company_ids": []int64{s.Company}}, "scope": s, "invoice": invoice, "operation": operation})
	if err != nil {
		return Result{}, ErrCheck
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, o.origin+"/json/2/hb.receipt/hb_exchange", bytes.NewReader(body))
	if err != nil {
		return Result{}, ErrCheck
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+o.token)
	req.Header.Set("X-Odoo-Database", o.database)
	resp, err := o.client.Do(req)
	if err != nil {
		return Result{}, ErrCheck
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return Result{}, ErrCheck
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 4097))
	var reply struct {
		Result
		Currency, Net, Tax, Gross string
		RatePPM                   int64
		PerLine                   *bool
	}
	if err != nil || len(data) > 4096 || json.Unmarshal(data, &reply) != nil {
		return Result{}, ErrCheck
	}
	if mode != nil && (reply.PerLine == nil || *reply.PerLine != mode.perLine || reply.RatePPM != mode.rate) {
		return Result{}, ErrCheck
	}
	if operation != "check" && (reply.Currency != s.Currency || reply.Net != invoice.Net || reply.Tax != invoice.Tax || reply.Gross != invoice.Gross) {
		return Result{}, ErrUnknown
	}
	return reply.Result, nil
}

func (o *odoo) Check(ctx context.Context, s Scope) error {
	result, err := o.exchange(ctx, s, "check", Invoice{})
	if err != nil || result != (Result{State: "mapping_checked"}) {
		return ErrCheck
	}
	return nil
}

func WithPrivateCA(origin, database, token string, pem []byte) (Registry, error) {
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(pem) {
		return nil, ErrCheck
	}
	r := Installed(origin, database, token)
	r["odoo19"].(*odoo).client.Transport = &http.Transport{TLSClientConfig: &tls.Config{MinVersion: tls.VersionTLS12, RootCAs: pool}}
	return r, nil
}
