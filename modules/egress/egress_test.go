package egress

import (
	"errors"
	"net/netip"
	"strconv"
	"testing"
)

func TestBlockedRanges(t *testing.T) {
	cases := map[string]bool{
		"0.0.0.0": true, "0.1.2.3": true, "127.0.0.1": true, "127.255.255.254": true, "10.1.2.3": true, "172.16.0.1": true, "172.31.255.255": true,
		"192.168.1.1": true, "100.64.0.1": true, "100.127.255.255": true, "169.254.1.1": true, "169.254.169.254": true, "192.0.0.8": true, "198.18.0.1": true,
		"198.19.255.255": true, "224.0.0.1": true, "239.255.255.255": true, "255.255.255.255": true, "::": true, "::1": true, "fc00::1": true, "fd12::1": true,
		"fe80::1": true, "64:ff9b::a00:1": true, "ff02::1": true, "fd00:ec2::254": true, "169.254.170.2": true, "::7f00:1": true, "::a00:1": true,
		"64:ff9b:1::1": true, "2002:a00:1::1": true, "2001::1": true, "2001:0:ffff::1": true, "240.0.0.1": true, "250.1.2.3": true, "100::1": true,
		"::ffff:127.0.0.1": true, "::ffff:10.0.0.1": true, "::ffff:100.64.0.1": true, "::ffff:0.0.0.0": true, "::ffff:169.254.169.254": true, "::ffff:192.168.0.1": true,
		"8.8.8.8": false, "203.0.113.10": false, "2001:1::1": false, "2003::1": false, "100:0:0:1::1": false, "239.0.0.0": true, "172.32.0.1": false, "100.128.0.1": false, "198.20.0.1": false, "2001:db8::1": false, "::ffff:8.8.8.8": false,
	}
	for text, want := range cases {
		addr := netip.MustParseAddr(text)
		if Blocked(addr) != want || Permitted(addr, nil) == want {
			t.Errorf("%s blocked=%v permitted=%v want blocked %v", text, Blocked(addr), Permitted(addr, nil), want)
		}
	}
	if !Blocked(netip.Addr{}) || Permitted(netip.Addr{}, nil) {
		t.Error("an invalid address passes")
	}
	if Permitted(netip.MustParseAddr("fe80::1%en0"), nil) {
		t.Error("a zoned link-local address passes")
	}
}

func TestAllowlistAndMetadata(t *testing.T) {
	allow, ok := ParseAllowlist("10.1.0.0/16,172.16.0.0/12,192.168.4.0/24,100.64.0.0/10,fd00::/8")
	if !ok || len(allow) != 5 {
		t.Fatalf("allowlist %v %v", allow, ok)
	}
	for text, want := range map[string]bool{"10.1.2.3": true, "::ffff:10.1.2.3": true, "10.2.0.1": false, "172.20.1.1": true, "192.168.4.9": true, "192.168.5.9": false,
		"100.64.1.1": true, "fd00::5": true, "fd00:ec2::254": false, "8.8.8.8": true} {
		if got := Permitted(netip.MustParseAddr(text), allow); got != want {
			t.Errorf("%s permitted %v", text, got)
		}
	}
	for _, bad := range []string{"127.0.0.0/8", "127.0.0.1/32", "0.0.0.0/8", "0.0.0.0/32", "::/128", "::1/128", "169.254.0.0/16", "169.254.169.254/32", "fe80::/10",
		"224.0.0.0/4", "ff00::/8", "255.255.255.255/32", "240.0.0.0/4", "192.0.0.0/24", "198.18.0.0/15", "64:ff9b::/96", "2002::/16", "2001::/32", "100::/64",
		"8.8.8.0/24", "10.0.0.1/8", "::ffff:10.0.0.0/104", "10.0.0.0/8,10.0.0.0/8", "nonsense", "0.0.0.0/0", "::/0", "10.0.0.0/7", "2001:db8::/32", ","} {
		if _, ok := ParseAllowlist(bad); ok {
			t.Errorf("allowlist %q accepted", bad)
		}
	}
	forced := prefixes("0.0.0.0/0", "::/0", "127.0.0.0/8", "169.254.0.0/16", "fe80::/10", "224.0.0.0/4", "ff00::/8", "fc00::/7")
	for _, text := range []string{"127.0.0.1", "::1", "0.0.0.0", "::", "169.254.169.254", "169.254.170.2", "fe80::1", "224.0.0.1", "ff02::1", "255.255.255.255",
		"::ffff:127.0.0.1", "::ffff:169.254.170.2", "fd00:ec2::254", "::7f00:1", "64:ff9b:1::1", "2002:7f00:1::1", "2001::1", "240.0.0.1", "100::1", "100.100.100.200"} {
		if Permitted(netip.MustParseAddr(text), forced) {
			t.Errorf("%s permitted by a forced allowlist", text)
		}
	}
	if Permitted(netip.MustParseAddr("100.100.100.200"), prefixes("100.64.0.0/10")) {
		t.Error("the 100.100.100.200 metadata address is permitted by a 100.64/10 allowlist")
	}
	if got, ok := ParseAllowlist(""); !ok || len(got) != 0 {
		t.Error("empty allowlist refused")
	}
}

func TestParseURL(t *testing.T) {
	for raw, want := range map[string]string{"https://hooks.example.com/in": "hooks.example.com:443", "https://Hooks.Example.com:8443/a?b=c": "hooks.example.com:8443",
		"https://203.0.113.5/x": "203.0.113.5:443", "https://[2001:db8::1]:9443/": "2001:db8::1:9443"} {
		host, port, ok := ParseURL(raw)
		if !ok || host+":"+strconv.Itoa(int(port)) != want {
			t.Errorf("%s gave %s %d %v", raw, host, port, ok)
		}
	}
	for _, raw := range []string{"", "http://hooks.example.com/", "https://user@hooks.example.com/", "https://user:pw@hooks.example.com/", "https:///x",
		"https://hooks.example.com:0/", "https://hooks.example.com:70000/", "https://hooks.example.com:/", "https://hooks.example.com/#f", "https://hooks example.com/",
		"https://127.1/", "https://-bad.example/", "https://[fe80::1%25en0]/", "ftp://hooks.example.com/", "https://hooks.example.com:08443/", "hooks.example.com"} {
		if _, _, ok := ParseURL(raw); ok {
			t.Errorf("%q accepted", raw)
		}
	}
}

var (
	ann  = Actor{ID: "ann", Kind: KindHuman}
	bob  = Actor{ID: "bob", Kind: KindHuman}
	bot  = Actor{ID: "bot", Kind: KindAssistant}
	tick = Actor{ID: "tick", Kind: KindSystem}
)

func reason(err error) string {
	var r Refusal
	if errors.As(err, &r) {
		return r.Reason
	}
	if err == nil {
		return ""
	}
	return err.Error()
}

func TestDualControl(t *testing.T) {
	if _, err := NewRegistry(Limits{}); !errors.Is(err, ErrInvalid) {
		t.Fatal("empty limits accepted")
	}
	r, err := NewRegistry(Limits{Workspaces: 1, Destinations: 2, Allowlist: 2})
	if err != nil {
		t.Fatal(err)
	}
	d := Destination{ID: "erp", URL: "https://erp.example.com/hook"}
	if _, err := r.Target("ws", "erp"); !errors.Is(err, ErrNotFound) {
		t.Errorf("unknown target %v", err)
	}
	for name, actor := range map[string]Actor{"assistant": bot, "system": tick, "invalid": {ID: "", Kind: KindHuman}} {
		if _, err := r.Propose("ws", d, actor); err == nil {
			t.Errorf("%s proposed", name)
		}
	}
	for _, bad := range []Destination{{ID: "erp", URL: "http://erp.example.com/"}, {ID: "erp", URL: "https://u@erp.example.com/"}, {ID: "", URL: d.URL},
		{ID: "erp", URL: d.URL, PrivateAllowlist: []netip.Prefix{netip.MustParsePrefix("8.8.8.0/24")}},
		{ID: "erp", URL: d.URL, PrivateAllowlist: []netip.Prefix{netip.MustParsePrefix("10.0.0.0/8"), netip.MustParsePrefix("10.0.0.0/8")}},
		{ID: "erp", URL: d.URL, PrivateAllowlist: []netip.Prefix{netip.MustParsePrefix("10.0.0.0/8"), netip.MustParsePrefix("127.0.0.0/8"), netip.MustParsePrefix("fd00::/8")}}} {
		if _, err := r.Propose("ws", bad, ann); !errors.Is(err, ErrInvalid) {
			t.Errorf("%v accepted: %v", bad, err)
		}
	}
	for _, never := range []string{"127.0.0.0/8", "0.0.0.0/8", "::/128", "::1/128", "169.254.0.0/16", "fe80::/10", "224.0.0.0/4", "ff00::/8", "255.255.255.255/32"} {
		bad := Destination{ID: "erp", URL: d.URL, PrivateAllowlist: []netip.Prefix{netip.MustParsePrefix(never)}}
		if _, err := r.Propose("ws", bad, ann); !errors.Is(err, ErrInvalid) {
			t.Errorf("allowlist %s proposed: %v", never, err)
		}
	}
	v, err := r.Propose("ws", d, ann)
	if err != nil || v.State != StateProposed || v.Pending == nil || v.Pending.Host != "erp.example.com" || v.Pending.Port != 443 || v.Proposer != "ann" {
		t.Fatalf("propose %+v %v", v, err)
	}
	if again, err := r.Propose("ws", d, ann); err != nil || again.State != StateProposed {
		t.Errorf("repeat %v", err)
	}
	if _, err := r.Propose("ws", d, bob); reason(err) != ReasonPending {
		t.Errorf("second proposer %v", err)
	}
	if _, err := r.Target("ws", "erp"); reason(err) != ReasonNotActive {
		t.Errorf("unapproved target %v", err)
	}
	if _, err := r.Approve("ws", "erp", ann); reason(err) != ReasonSelfApproval {
		t.Errorf("self approval %v", err)
	}
	if _, err := r.Approve("ws", "erp", bot); reason(err) != ReasonAINotAllowed {
		t.Errorf("assistant approval %v", err)
	}
	if v, err = r.Approve("ws", "erp", bob); err != nil || v.State != StateActive || v.Approver != "bob" || v.Pending != nil {
		t.Fatalf("approve %+v %v", v, err)
	}
	if _, err := r.Approve("ws", "erp", bob); reason(err) != ReasonNotPending {
		t.Errorf("approve twice %v", err)
	}
	got, err := r.Target("ws", "erp")
	if err != nil || got.URL != d.URL || got.Host != "erp.example.com" {
		t.Fatalf("target %+v %v", got, err)
	}
	if _, err := r.Propose("ws", d, bob); !errors.Is(err, ErrConflict) {
		t.Errorf("same active config %v", err)
	}
	changed := Destination{ID: "erp", URL: "https://erp2.example.com/hook", PrivateAllowlist: []netip.Prefix{netip.MustParsePrefix("10.0.0.0/8")}}
	if v, err = r.Propose("ws", changed, bob); err != nil || v.State != StateActive || v.Destination.URL != d.URL || v.Pending.URL != changed.URL {
		t.Fatalf("change proposal %+v %v", v, err)
	}
	if got, _ := r.Target("ws", "erp"); got.URL != d.URL {
		t.Errorf("a pending change took effect: %s", got.URL)
	}
	if v, err = r.Close("ws", "erp", ReasonRequesterLostRight); err != nil || v.Pending != nil || v.Reason != ReasonRequesterLostRight {
		t.Errorf("close %+v %v", v, err)
	}
	if _, err := r.Close("ws", "erp", ReasonRequesterLostRight); reason(err) != ReasonNotPending {
		t.Errorf("close twice %v", err)
	}
	if _, err := r.Propose("ws", changed, bob); err != nil {
		t.Fatal(err)
	}
	if v, err = r.Approve("ws", "erp", ann); err != nil || v.Destination.URL != changed.URL || len(v.Destination.PrivateAllowlist) != 1 {
		t.Fatalf("change approved %+v %v", v, err)
	}
	v.Destination.PrivateAllowlist[0] = netip.MustParsePrefix("127.0.0.0/8")
	if got, _ := r.Target("ws", "erp"); got.PrivateAllowlist[0] != netip.MustParsePrefix("10.0.0.0/8") {
		t.Error("a view aliases the registry")
	}
	if v, err = r.Stop("ws", "erp", ann); err != nil || v.State != StateStopped {
		t.Fatalf("stop %+v %v", v, err)
	}
	if _, err := r.Target("ws", "erp"); reason(err) != ReasonNotActive {
		t.Errorf("stopped target %v", err)
	}
	if _, err := r.Stop("ws", "erp", ann); reason(err) != ReasonNotActive {
		t.Errorf("stop twice %v", err)
	}
	if _, err := r.Propose("ws", changed, ann); err != nil {
		t.Fatal(err)
	}
	if v, err = r.Approve("ws", "erp", bob); err != nil || v.State != StateActive {
		t.Fatalf("resume %+v %v", v, err)
	}
	if v, err = r.Revoke("ws", "erp", bob); err != nil || v.State != StateRevoked {
		t.Fatalf("revoke %+v %v", v, err)
	}
	for name, err := range map[string]error{"propose": second(r.Propose("ws", d, ann)), "approve": second(r.Approve("ws", "erp", bob)),
		"stop": second(r.Stop("ws", "erp", ann)), "revoke": second(r.Revoke("ws", "erp", ann))} {
		if reason(err) != ReasonRevoked {
			t.Errorf("%s after revoke %v", name, err)
		}
	}
	if _, err := r.Target("ws", "erp"); reason(err) != ReasonNotActive {
		t.Errorf("revoked target %v", err)
	}
	if _, err := r.Propose("ws", Destination{ID: "two", URL: d.URL}, ann); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Propose("ws", Destination{ID: "three", URL: d.URL}, ann); !errors.Is(err, ErrLimit) {
		t.Errorf("destination limit %v", err)
	}
	if _, err := r.Propose("other", d, ann); !errors.Is(err, ErrLimit) {
		t.Errorf("workspace limit %v", err)
	}
	list, err := r.List("ws")
	if err != nil || len(list) != 2 || list[0].Destination.ID != "erp" || list[1].Destination.ID != "two" {
		t.Errorf("list %+v %v", list, err)
	}
	if list, _ := r.List("other"); len(list) != 0 {
		t.Error("another workspace lists destinations")
	}
	if _, err := r.Destination("other", "erp"); !errors.Is(err, ErrNotFound) {
		t.Errorf("another workspace reads %v", err)
	}
	if _, err := r.List(""); !errors.Is(err, ErrInvalid) {
		t.Error("invalid workspace listed")
	}
	if _, err := r.Close("ws", "two", "bad reason"); !errors.Is(err, ErrInvalid) {
		t.Error("invalid close reason")
	}
}

func second[T any](_ T, err error) error { return err }
