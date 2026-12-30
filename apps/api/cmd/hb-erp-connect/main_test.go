package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestConnectInput(t *testing.T) {
	var out bytes.Buffer
	if run([]string{"list"}, nil, &out) != nil || strings.TrimSpace(out.String()) != `["odoo19"]` {
		t.Fatal("providers")
	}
	for _, op := range []string{"post", "check", "submit", "status"} {
		out.Reset()
		if run([]string{op}, strings.NewReader(`{"Connection":"x","Connection":"y"}`), &out) == nil || out.Len() != 0 {
			t.Fatal(op)
		}
	}
}
