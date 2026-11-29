package server

import (
	"context"
	"crypto/x509"
	"errors"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/egress"
	"github.com/myblueton-sw/hybrid_billing/modules/webhooks"
)

type senderRig struct {
	srv      *httptest.Server
	port     uint16
	mu       sync.Mutex
	resolved int
	dialled  []string
	answers  [][]netip.Addr
	hits     atomic.Int32
}

func newSenderRig(t *testing.T, handler http.HandlerFunc) *senderRig {
	t.Helper()
	rig := &senderRig{}
	rig.srv = httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rig.hits.Add(1)
		handler(w, r)
	}))
	rig.srv.Config.ErrorLog = log.New(io.Discard, "", 0)
	rig.srv.StartTLS()
	t.Cleanup(rig.srv.Close)
	_, port, _ := net.SplitHostPort(rig.srv.Listener.Addr().String())
	n, _ := strconv.Atoi(port)
	rig.port = uint16(n)
	return rig
}

func (rig *senderRig) sender() *webhookSender {
	roots := x509.NewCertPool()
	roots.AddCert(rig.srv.Certificate())
	dialer := &net.Dialer{}
	return &webhookSender{
		resolve: func(_ context.Context, host string) ([]netip.Addr, error) {
			rig.mu.Lock()
			defer rig.mu.Unlock()
			rig.resolved++
			if len(rig.answers) == 0 {
				return nil, errors.New("no answer")
			}
			next := rig.answers[0]
			if len(rig.answers) > 1 {
				rig.answers = rig.answers[1:]
			}
			return next, nil
		},
		dial: func(ctx context.Context, network, address string) (net.Conn, error) {
			rig.mu.Lock()
			rig.dialled = append(rig.dialled, address)
			rig.mu.Unlock()
			return dialer.DialContext(ctx, network, rig.srv.Listener.Addr().String())
		},
		roots: roots, connect: webhookConnect, total: webhookTotal, body: webhookBody, now: time.Now,
	}
}

func (rig *senderRig) answer(addrs ...string) {
	rig.mu.Lock()
	defer rig.mu.Unlock()
	rig.answers = nil
	for _, a := range addrs {
		rig.answers = append(rig.answers, []netip.Addr{netip.MustParseAddr(a)})
	}
}

func (rig *senderRig) destination(host string, allow ...string) egress.Destination {
	prefixes := []netip.Prefix{}
	for _, p := range allow {
		prefixes = append(prefixes, netip.MustParsePrefix(p))
	}
	return egress.Destination{ID: "hook", URL: "https://" + net.JoinHostPort(host, strconv.Itoa(int(rig.port))) + "/hook", Host: host, Port: rig.port,
		PrivateAllowlist: prefixes}
}

var testSigned = webhooks.Signed{Delivery: "delivery-1", Body: []byte(`{"id":"e1"}`), Signature: []byte("sig"), Headers: map[string]string{"webhook-delivery": "delivery-1"}}

func ok200(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) }

func TestWebhookSenderDefaults(t *testing.T) {
	w := newWebhookSender()
	if w.connect != 5*time.Second || w.total != 10*time.Second || w.body != 64<<10 || w.roots != nil {
		t.Errorf("defaults %v %v %v", w.connect, w.total, w.body)
	}
	tr := w.transport(egress.Destination{Host: "hooks.example.com", Port: 443}, netip.MustParseAddr("203.0.113.10"))
	if tr.Proxy != nil || tr.TLSClientConfig.ServerName != "hooks.example.com" || tr.TLSClientConfig.InsecureSkipVerify || !tr.DisableKeepAlives ||
		tr.MaxResponseHeaderBytes != 64<<10 || tr.TLSHandshakeTimeout != 5*time.Second {
		t.Errorf("transport %+v", tr)
	}
	if _, err := tr.DialContext(context.Background(), "tcp", "203.0.113.10:443"); !errors.Is(err, errUnpinned) {
		t.Errorf("an address other than the destination was dialled: %v", err)
	}
}

func TestWebhookSenderBlocksAddresses(t *testing.T) {
	rig := newSenderRig(t, ok200)
	w := rig.sender()
	blocked := []string{"0.0.0.0", "0.0.0.1", "127.0.0.1", "10.0.0.1", "172.16.5.4", "192.168.0.1", "100.64.0.1", "100.100.100.200", "169.254.10.10",
		"169.254.169.254", "192.0.0.10", "198.18.0.1", "224.0.0.1", "255.255.255.255", "::", "::1", "fc00::1", "fd00:ec2::254", "fe80::1", "64:ff9b::7f00:1",
		"ff02::1", "::ffff:127.0.0.1", "::ffff:10.0.0.1", "::ffff:100.64.0.1", "::ffff:0.0.0.0", "::ffff:169.254.169.254", "::ffff:192.168.1.1"}
	for _, a := range blocked {
		rig.answer(a)
		if got := w.send(context.Background(), rig.destination("example.com"), testSigned); got.outcome.Status != webhooks.StatusRejected || got.reason != "blocked_address" {
			t.Errorf("%s: %+v", a, got)
		}
	}
	allowAll := []string{"0.0.0.0/8", "127.0.0.0/8", "10.0.0.0/8", "169.254.0.0/16", "fc00::/7"}
	for _, a := range []string{"169.254.169.254", "::ffff:169.254.169.254", "fd00:ec2::254"} {
		rig.answer(a)
		if got := w.send(context.Background(), rig.destination("example.com", allowAll...), testSigned); got.outcome.Status != webhooks.StatusRejected {
			t.Errorf("allowlisted metadata %s: %+v", a, got)
		}
	}
	if got := w.send(context.Background(), rig.destination("127.0.0.1"), testSigned); got.outcome.Status != webhooks.StatusRejected {
		t.Errorf("a literal loopback host: %+v", got)
	}
	if got := w.send(context.Background(), rig.destination("::ffff:127.0.0.1"), testSigned); got.outcome.Status != webhooks.StatusRejected {
		t.Errorf("a literal mapped loopback host: %+v", got)
	}
	if len(rig.dialled) != 0 || rig.hits.Load() != 0 {
		t.Errorf("a blocked address was dialled: %v", rig.dialled)
	}
	for _, a := range []string{"127.0.0.1", "::1", "0.0.0.0", "169.254.170.2", "fe80::1", "224.0.0.1", "255.255.255.255"} {
		rig.answer(a)
		if got := w.send(context.Background(), rig.destination("example.com", "127.0.0.0/8", "0.0.0.0/8", "169.254.0.0/16", "fe80::/10", "224.0.0.0/4", "0.0.0.0/0", "::/0"),
			testSigned); got.outcome.Status != webhooks.StatusRejected {
			t.Errorf("%s with a forced allowlist: %+v", a, got)
		}
	}
	if len(rig.dialled) != 0 {
		t.Errorf("a never-permitted address was dialled: %v", rig.dialled)
	}
	rig.answer("::ffff:10.9.8.7")
	if got := w.send(context.Background(), rig.destination("example.com", "10.0.0.0/8"), testSigned); got.outcome.Status != webhooks.StatusDelivered {
		t.Errorf("an allowlisted mapped private address: %+v", got)
	}
	if rig.dialled[0] != "10.9.8.7:"+strconv.Itoa(int(rig.port)) {
		t.Errorf("the mapped address was not unmapped: %v", rig.dialled)
	}
	rig.answer()
	if got := w.send(context.Background(), rig.destination("example.com"), testSigned); got.outcome.Status != webhooks.StatusFailed || got.reason != "resolve_failed" {
		t.Errorf("a failed resolution: %+v", got)
	}
}

func TestWebhookSenderPinsAgainstRebinding(t *testing.T) {
	rig := newSenderRig(t, ok200)
	w := rig.sender()
	rig.answer("203.0.113.10", "10.0.0.5")
	d := rig.destination("example.com")
	port := ":" + strconv.Itoa(int(rig.port))
	if got := w.send(context.Background(), d, testSigned); got.outcome.Status != webhooks.StatusDelivered {
		t.Fatalf("public answer: %+v", got)
	}
	if rig.resolved != 1 || len(rig.dialled) != 1 || rig.dialled[0] != "203.0.113.10"+port {
		t.Fatalf("pinned %d %v", rig.resolved, rig.dialled)
	}
	if got := w.send(context.Background(), d, testSigned); got.outcome.Status != webhooks.StatusRejected {
		t.Errorf("rebound answer: %+v", got)
	}
	if rig.resolved != 2 || len(rig.dialled) != 1 || rig.hits.Load() != 1 {
		t.Errorf("the rebound address was used %d %v", rig.resolved, rig.dialled)
	}
	rig.mu.Lock()
	rig.answers = [][]netip.Addr{{netip.MustParseAddr("10.0.0.7"), netip.MustParseAddr("198.51.100.4")}}
	rig.mu.Unlock()
	if got := w.send(context.Background(), d, testSigned); got.outcome.Status != webhooks.StatusDelivered || rig.dialled[1] != "198.51.100.4"+port {
		t.Errorf("first permitted address %+v %v", got, rig.dialled)
	}
}

func TestWebhookSenderIgnoresProxyEnvironment(t *testing.T) {
	var proxied atomic.Int32
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		proxied.Add(1)
		w.WriteHeader(http.StatusOK)
	}))
	defer proxy.Close()
	for _, name := range []string{"HTTPS_PROXY", "https_proxy", "HTTP_PROXY", "http_proxy", "ALL_PROXY", "all_proxy"} {
		t.Setenv(name, proxy.URL)
	}
	t.Setenv("NO_PROXY", "")
	rig := newSenderRig(t, ok200)
	rig.answer("203.0.113.10")
	if got := rig.sender().send(context.Background(), rig.destination("example.com"), testSigned); got.outcome.Status != webhooks.StatusDelivered {
		t.Fatalf("send %+v", got)
	}
	if proxied.Load() != 0 || rig.hits.Load() != 1 {
		t.Errorf("proxy %d destination %d", proxied.Load(), rig.hits.Load())
	}
}

func TestWebhookSenderVerifiesHostname(t *testing.T) {
	rig := newSenderRig(t, ok200)
	rig.answer("203.0.113.10")
	if got := rig.sender().send(context.Background(), rig.destination("hooks.other.test"), testSigned); got.outcome.Status != webhooks.StatusFailed ||
		got.reason != "not_sent" {
		t.Errorf("a name mismatch: %+v", got)
	}
	if rig.hits.Load() != 0 {
		t.Error("a request reached a server with the wrong name")
	}
}

func TestWebhookSenderRefusesRedirects(t *testing.T) {
	var followed atomic.Int32
	for _, code := range []int{301, 302, 303, 307, 308} {
		rig := newSenderRig(t, func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/hook" {
				followed.Add(1)
				return
			}
			http.Redirect(w, r, "/elsewhere", code)
		})
		rig.answer("203.0.113.10")
		got := rig.sender().send(context.Background(), rig.destination("example.com"), testSigned)
		if got.outcome.Status != webhooks.StatusRejected || got.reason != "redirect_refused" || rig.hits.Load() != 1 {
			t.Errorf("%d: %+v hits %d", code, got, rig.hits.Load())
		}
	}
	if followed.Load() != 0 {
		t.Errorf("followed %d redirects", followed.Load())
	}
}

func TestWebhookSenderMapsStatuses(t *testing.T) {
	at := time.Date(2026, 11, 29, 12, 0, 0, 0, time.UTC)
	cases := []struct {
		code   int
		after  string
		status string
		wait   time.Duration
	}{
		{200, "", webhooks.StatusDelivered, 0}, {204, "", webhooks.StatusDelivered, 0}, {429, "7", webhooks.StatusThrottled, 7 * time.Second},
		{429, at.Add(30 * time.Second).Format(http.TimeFormat), webhooks.StatusThrottled, 30 * time.Second}, {429, "", webhooks.StatusThrottled, 0},
		{429, "-3", webhooks.StatusThrottled, 0}, {429, at.Add(-time.Minute).Format(http.TimeFormat), webhooks.StatusThrottled, 0},
		{400, "", webhooks.StatusRejected, 0}, {404, "", webhooks.StatusRejected, 0}, {500, "", webhooks.StatusFailed, 0}, {503, "", webhooks.StatusFailed, 0},
	}
	for _, c := range cases {
		rig := newSenderRig(t, func(w http.ResponseWriter, r *http.Request) {
			if c.after != "" {
				w.Header().Set("Retry-After", c.after)
			}
			w.WriteHeader(c.code)
		})
		rig.answer("203.0.113.10")
		w := rig.sender()
		w.now = func() time.Time { return at }
		got := w.send(context.Background(), rig.destination("example.com"), testSigned)
		if got.outcome.Status != c.status || got.outcome.RetryAfter != c.wait {
			t.Errorf("%d %q: %+v", c.code, c.after, got)
		}
	}
}

func TestWebhookSenderSendsTheSignedRequest(t *testing.T) {
	var seen *http.Request
	var body []byte
	rig := newSenderRig(t, func(w http.ResponseWriter, r *http.Request) {
		seen, body = r, readAll(r.Body)
		w.WriteHeader(http.StatusAccepted)
	})
	rig.answer("203.0.113.10")
	if got := rig.sender().send(context.Background(), rig.destination("example.com"), testSigned); got.outcome.Status != webhooks.StatusDelivered {
		t.Fatalf("send %+v", got)
	}
	if seen.Method != http.MethodPost || seen.URL.Path != "/hook" || string(body) != `{"id":"e1"}` || seen.Header.Get("webhook-delivery") != "delivery-1" ||
		seen.Header.Get("webhook-signature") != "c2ln" || seen.Header.Get("content-type") != webhookContentType || seen.Host != "example.com:"+strconv.Itoa(int(rig.port)) {
		t.Errorf("request %s %s %q %v", seen.Method, seen.URL, body, seen.Header)
	}
}

func readAll(r io.Reader) []byte {
	out, _ := io.ReadAll(r)
	return out
}

func TestWebhookSenderCaps(t *testing.T) {
	for _, c := range []struct {
		size      int
		code      int
		status    string
		truncated bool
	}{{webhookBody, 200, webhooks.StatusDelivered, false}, {webhookBody + 1, 200, webhooks.StatusDelivered, true}, {4 * webhookBody, 500, webhooks.StatusFailed, true},
		{4 * webhookBody, 400, webhooks.StatusRejected, true}} {
		rig := newSenderRig(t, func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(c.code)
			_, _ = w.Write([]byte(strings.Repeat("x", c.size)))
		})
		rig.answer("203.0.113.10")
		if got := rig.sender().send(context.Background(), rig.destination("example.com"), testSigned); got.outcome.Status != c.status || got.truncated != c.truncated {
			t.Errorf("a %d byte %d response: %+v", c.size, c.code, got)
		}
	}
	release := make(chan struct{})
	defer close(release)
	slow := newSenderRig(t, func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-release:
		case <-r.Context().Done():
		}
	})
	slow.answer("203.0.113.10")
	w := slow.sender()
	w.total = 200 * time.Millisecond
	began := time.Now()
	got := w.send(context.Background(), slow.destination("example.com"), testSigned)
	if got.outcome.Status != webhooks.StatusUnknown || got.reason != "no_response" || time.Since(began) > 3*time.Second {
		t.Errorf("a slow response: %+v after %v", got, time.Since(began))
	}
	trickle := newSenderRig(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("x"))
		w.(http.Flusher).Flush()
		select {
		case <-release:
		case <-r.Context().Done():
		}
	})
	trickle.answer("203.0.113.10")
	w = trickle.sender()
	w.total = 200 * time.Millisecond
	if got := w.send(context.Background(), trickle.destination("example.com"), testSigned); got.outcome.Status != webhooks.StatusUnknown || got.reason != "response_unread" {
		t.Errorf("a slow body: %+v", got)
	}
	hang := newSenderRig(t, ok200)
	hang.answer("203.0.113.10")
	w = hang.sender()
	w.connect = 100 * time.Millisecond
	var bounded atomic.Bool
	w.dial = func(ctx context.Context, _, _ string) (net.Conn, error) {
		deadline, set := ctx.Deadline()
		bounded.Store(set && time.Until(deadline) <= 100*time.Millisecond)
		<-ctx.Done()
		return nil, ctx.Err()
	}
	began = time.Now()
	if got := w.send(context.Background(), hang.destination("example.com"), testSigned); got.outcome.Status != webhooks.StatusFailed || got.reason != "not_sent" ||
		time.Since(began) > 3*time.Second || !bounded.Load() {
		t.Errorf("a connect that never completes: %+v after %v", got, time.Since(began))
	}
}
