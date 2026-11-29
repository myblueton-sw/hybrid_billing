package egress

import (
	"net"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
)

var privateRanges = prefixes("10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16", "100.64.0.0/10", "fc00::/7")

var neverRanges = prefixes("0.0.0.0/8", "127.0.0.0/8", "169.254.0.0/16", "192.0.0.0/24", "198.18.0.0/15", "224.0.0.0/4", "240.0.0.0/4",
	"255.255.255.255/32", "::/96", "::1/128", "fe80::/10", "ff00::/8", "64:ff9b::/96", "64:ff9b:1::/48", "2002::/16", "2001::/32", "100::/64")

var metadataAddresses = []netip.Addr{
	netip.MustParseAddr("169.254.169.254"),
	netip.MustParseAddr("fd00:ec2::254"),
	netip.MustParseAddr("100.100.100.200"),
}

func prefixes(texts ...string) []netip.Prefix {
	out := make([]netip.Prefix, 0, len(texts))
	for _, text := range texts {
		out = append(out, netip.MustParsePrefix(text))
	}
	return out
}

func normal(addr netip.Addr) netip.Addr { return addr.WithZone("").Unmap() }

func within(a netip.Addr, ranges []netip.Prefix) bool {
	for _, p := range ranges {
		if p.Contains(a) {
			return true
		}
	}
	return false
}

func Blocked(addr netip.Addr) bool {
	a := normal(addr)
	return !a.IsValid() || within(a, neverRanges) || within(a, privateRanges)
}

func Metadata(addr netip.Addr) bool {
	a := normal(addr)
	for _, m := range metadataAddresses {
		if a == m {
			return true
		}
	}
	return false
}

func Permitted(addr netip.Addr, allowlist []netip.Prefix) bool {
	a := normal(addr)
	switch {
	case !a.IsValid(), Metadata(a), within(a, neverRanges):
		return false
	case !within(a, privateRanges):
		return true
	}
	for _, p := range allowlist {
		if privatePrefix(p) && p.Contains(a) {
			return true
		}
	}
	return false
}

func privatePrefix(p netip.Prefix) bool {
	if !p.IsValid() || p != p.Masked() || p.Addr().Is4In6() || p.Addr().Zone() != "" {
		return false
	}
	for _, b := range privateRanges {
		if b.Addr().Is4() == p.Addr().Is4() && b.Bits() <= p.Bits() && b.Contains(p.Addr()) {
			return true
		}
	}
	return false
}

func ParseAllowlist(text string) ([]netip.Prefix, bool) {
	out := []netip.Prefix{}
	if text == "" {
		return out, true
	}
	seen := map[netip.Prefix]bool{}
	for _, part := range strings.Split(text, ",") {
		p, err := netip.ParsePrefix(part)
		if err != nil || !privatePrefix(p) || seen[p] {
			return nil, false
		}
		seen[p] = true
		out = append(out, p)
	}
	return out, true
}

func ParseURL(raw string) (string, uint16, bool) {
	if raw == "" || len(raw) > maxURLBytes {
		return "", 0, false
	}
	for index := 0; index < len(raw); index++ {
		if raw[index] <= ' ' || raw[index] >= 0x7f {
			return "", 0, false
		}
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.User != nil || u.Opaque != "" || u.Fragment != "" || u.Host == "" || strings.Contains(raw, "#") {
		return "", 0, false
	}
	host := strings.ToLower(u.Hostname())
	if host == "" || strings.Contains(host, "%") {
		return "", 0, false
	}
	port := uint64(443)
	if text := u.Port(); text != "" {
		port, err = strconv.ParseUint(text, 10, 16)
		if err != nil || port == 0 || strconv.FormatUint(port, 10) != text {
			return "", 0, false
		}
	} else if strings.HasSuffix(u.Host, ":") {
		return "", 0, false
	}
	if _, err := netip.ParseAddr(host); err != nil && !validHost(host) {
		return "", 0, false
	}
	return host, uint16(port), true
}

func validHost(host string) bool {
	if len(host) > 253 || net.ParseIP(host) != nil {
		return false
	}
	numeric := false
	for _, label := range strings.Split(strings.TrimSuffix(host, "."), ".") {
		if label == "" || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
			return false
		}
		numeric = true
		for index := 0; index < len(label); index++ {
			c := label[index]
			if !(c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '-') {
				return false
			}
			numeric = numeric && c >= '0' && c <= '9'
		}
	}
	return !numeric
}
