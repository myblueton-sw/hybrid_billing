package server

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptrace"
	"net/netip"
	"strconv"
	"sync/atomic"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/egress"
	"github.com/myblueton-sw/hybrid_billing/modules/webhooks"
)

const (
	webhookConnect     = 5 * time.Second
	webhookTotal       = 10 * time.Second
	webhookBody        = 64 << 10
	webhookContentType = "application/cloudevents+json"
)

var (
	errBlockedAddress = errors.New("no resolved address of the destination is permitted")
	errUnpinned       = errors.New("the transport asked for an address other than the destination")
)

type webhookSender struct {
	resolve func(context.Context, string) ([]netip.Addr, error)
	dial    func(context.Context, string, string) (net.Conn, error)
	roots   *x509.CertPool
	connect time.Duration
	total   time.Duration
	body    int64
	now     func() time.Time
}

func newWebhookSender() *webhookSender {
	dialer := &net.Dialer{}
	return &webhookSender{
		resolve: func(ctx context.Context, host string) ([]netip.Addr, error) {
			return net.DefaultResolver.LookupNetIP(ctx, "ip", host)
		},
		dial: dialer.DialContext, connect: webhookConnect, total: webhookTotal, body: webhookBody, now: time.Now,
	}
}

type sent struct {
	outcome   webhooks.Outcome
	reason    string
	truncated bool
}

func (w *webhookSender) pin(ctx context.Context, d egress.Destination) (netip.Addr, error) {
	addrs := []netip.Addr{}
	if literal, err := netip.ParseAddr(d.Host); err == nil {
		addrs = append(addrs, literal)
	} else {
		resolved, err := w.resolve(ctx, d.Host)
		if err != nil {
			return netip.Addr{}, err
		}
		addrs = resolved
	}
	for _, a := range addrs {
		if egress.Permitted(a, d.PrivateAllowlist) {
			return a.WithZone("").Unmap(), nil
		}
	}
	return netip.Addr{}, errBlockedAddress
}

func (w *webhookSender) transport(d egress.Destination, pinned netip.Addr) *http.Transport {
	expected := net.JoinHostPort(d.Host, strconv.Itoa(int(d.Port)))
	target := netip.AddrPortFrom(pinned, d.Port).String()
	return &http.Transport{
		Proxy: nil,
		DialContext: func(ctx context.Context, network, address string) (net.Conn, error) {
			if address != expected {
				return nil, errUnpinned
			}
			bounded, cancel := context.WithTimeout(ctx, w.connect)
			defer cancel()
			return w.dial(bounded, "tcp", target)
		},
		TLSClientConfig:        &tls.Config{ServerName: d.Host, RootCAs: w.roots, MinVersion: tls.VersionTLS12},
		TLSHandshakeTimeout:    w.connect,
		DisableKeepAlives:      true,
		MaxResponseHeaderBytes: w.body,
	}
}

func (w *webhookSender) send(ctx context.Context, d egress.Destination, signed webhooks.Signed) sent {
	ctx, cancel := context.WithTimeout(ctx, w.total)
	defer cancel()
	pinned, err := w.pin(ctx, d)
	switch {
	case errors.Is(err, errBlockedAddress):
		return sent{webhooks.Outcome{Status: webhooks.StatusRejected}, "blocked_address", false}
	case err != nil:
		return sent{webhooks.Outcome{Status: webhooks.StatusFailed}, "resolve_failed", false}
	}
	transport := w.transport(d, pinned)
	defer transport.CloseIdleConnections()
	client := &http.Client{Transport: transport, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	var wrote atomic.Bool
	traced := httptrace.WithClientTrace(ctx, &httptrace.ClientTrace{WroteRequest: func(info httptrace.WroteRequestInfo) { wrote.Store(info.Err == nil) }})
	req, err := http.NewRequestWithContext(traced, http.MethodPost, d.URL, bytes.NewReader(signed.Body))
	if err != nil {
		return sent{webhooks.Outcome{Status: webhooks.StatusFailed}, "request_invalid", false}
	}
	for name, value := range signed.Headers {
		req.Header.Set(name, value)
	}
	req.Header.Set("content-type", webhookContentType)
	req.Header.Set("webhook-signature", base64.StdEncoding.EncodeToString(signed.Signature))
	resp, err := client.Do(req)
	if err != nil {
		if wrote.Load() {
			return sent{webhooks.Outcome{Status: webhooks.StatusUnknown}, "no_response", false}
		}
		return sent{webhooks.Outcome{Status: webhooks.StatusFailed}, "not_sent", false}
	}
	defer resp.Body.Close()
	read, err := io.Copy(io.Discard, io.LimitReader(resp.Body, w.body+1))
	if err != nil && read <= w.body {
		return sent{webhooks.Outcome{Status: webhooks.StatusUnknown}, "response_unread", false}
	}
	got := w.classify(resp)
	got.truncated = read > w.body
	return got
}

func (w *webhookSender) classify(resp *http.Response) sent {
	code := resp.StatusCode
	switch {
	case code >= 200 && code < 300:
		return sent{webhooks.Outcome{Status: webhooks.StatusDelivered}, "", false}
	case code == http.StatusTooManyRequests:
		return sent{webhooks.Outcome{Status: webhooks.StatusThrottled, RetryAfter: w.retryAfter(resp.Header.Get("Retry-After"))}, "", false}
	case code >= 300 && code < 400:
		return sent{webhooks.Outcome{Status: webhooks.StatusRejected}, "redirect_refused", false}
	case code >= 400 && code < 500:
		return sent{webhooks.Outcome{Status: webhooks.StatusRejected}, "client_error", false}
	}
	return sent{webhooks.Outcome{Status: webhooks.StatusFailed}, "server_error", false}
}

func (w *webhookSender) retryAfter(text string) time.Duration {
	if text == "" {
		return 0
	}
	if seconds, err := strconv.ParseUint(text, 10, 32); err == nil && strconv.FormatUint(seconds, 10) == text {
		return time.Duration(seconds) * time.Second
	}
	if at, err := http.ParseTime(text); err == nil {
		return max(at.Sub(w.now()), 0)
	}
	return 0
}

type pendingSend struct {
	lease  webhooks.Lease
	target egress.Destination
	signed webhooks.Signed
	ready  bool
}

func (s *Server) deliverWebhooks(ctx context.Context, limit int, actor webhooks.Actor) ([]webhooks.DeliveryView, error) {
	ws := s.bootWorkspace
	s.domain.Lock()
	leases, err := s.dispatchDeliveries(limit, actor)
	if err != nil {
		s.domain.Unlock()
		return nil, err
	}
	pending := []pendingSend{}
	for _, lease := range leases {
		var signed webhooks.Signed
		if err := s.webhookCall("confirm", func() (err error) { signed, err = s.webhooks.Confirm(ws, lease.Delivery, lease.Token, actor); return }); err != nil {
			continue
		}
		target, err := s.egress.Target(ws, lease.Destination)
		pending = append(pending, pendingSend{lease: lease, target: target, signed: signed, ready: err == nil})
	}
	s.domain.Unlock()
	outcomes := make([]webhooks.Outcome, len(pending))
	for index, p := range pending {
		outcomes[index] = webhooks.Outcome{Status: webhooks.StatusFailed}
		if p.ready {
			got := s.sender.send(ctx, p.target, p.signed)
			outcomes[index] = got.outcome
			if got.truncated {
				s.log.Warn("webhook_response_truncated", "delivery", p.lease.Delivery, "status", got.outcome.Status)
			}
		}
	}
	s.domain.Lock()
	defer s.domain.Unlock()
	out := []webhooks.DeliveryView{}
	var errs []error
	for index, p := range pending {
		var v webhooks.DeliveryView
		err := s.webhookCall("report", func() (err error) {
			v, err = s.webhooks.Report(ws, p.lease.Delivery, p.lease.Token, outcomes[index], actor)
			return
		})
		if err != nil {
			errs = append(errs, err)
			continue
		}
		out = append(out, v)
	}
	return out, errors.Join(errs...)
}
