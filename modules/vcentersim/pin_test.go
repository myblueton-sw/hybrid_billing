package vcentersim

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"testing"
	"time"
)

const (
	pinnedFixture = "d8ea10df7d7d573f63cf878a4d8aabcc479365da144594d53561da85d09473d0"
	pinnedHistory = "2ad0bab9e5276a9db28e84451788098287ba1fb96f2b05ac59bce7f7eb7e9869 734272 7"
)

func TestTheFixtureDigestIsPinned(t *testing.T) {
	if got := Fixture(); got != pinnedFixture {
		t.Errorf("the fixture digest is %s; a fixture or generator change needs a reviewed change of pinnedFixture", got)
	}
}

func TestTheGeneratedHistoryIsPinned(t *testing.T) {
	s := simulator(t, FaultPlan{})
	hash := sha256.New()
	samples, events := 0, 0
	for from := september; from.Before(december); from = from.Add(24 * time.Hour) {
		to := from.Add(24 * time.Hour)
		day := struct {
			Inventory any
			Events    any
		}{s.fixture.inventory(to), s.fixture.events(from, to)}
		encoded, err := json.Marshal(day)
		if err != nil {
			t.Fatal(err)
		}
		hash.Write(encoded)
		events += len(s.fixture.events(from, to))
		for _, sample := range s.fixture.samples(from, to) {
			fmt.Fprintf(hash, "%s|%s|%s|%s|%d|%d|%s\n", sample.Asset, sample.Counter, sample.Unit, sample.Instance, sample.Interval, sample.At.Unix(), sample.Value)
			samples++
		}
	}
	if got := fmt.Sprintf("%x %d %d", hash.Sum(nil), samples, events); got != pinnedHistory {
		t.Errorf("the generated history is %s; a generator change needs a reviewed change of pinnedHistory and a new generator version", got)
	}
}
