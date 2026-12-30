package server

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

var wallCalls = regexp.MustCompile(`\b(time\.(Now|Since|Until|After|AfterFunc|Tick|NewTicker|NewTimer)|context\.(WithDeadline|WithTimeout))\(`)

func TestOneServerClock(t *testing.T) {
	files, _ := filepath.Glob("*.go")
	more, _ := filepath.Glob("../cmd/hb-api/*.go")
	allowed := map[string]int{"clock.go": 6, "../cmd/hb-api/main.go": 1, "../cmd/hb-api/focusread.go": 1, "webhooksender.go": 2, "fxfetch.go": 1}
	for _, name := range append(files, more...) {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		data, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		found := wallCalls.FindAllString(string(data), -1)
		if len(found) != allowed[name] {
			t.Errorf("%s calls the wall clock %v", name, found)
		}
	}
	main, _ := os.ReadFile("../cmd/hb-api/main.go")
	if !strings.Contains(string(main), "context.WithTimeout(context.Background(), 5*time.Second)") {
		t.Error("the shutdown deadline moved")
	}
	fetch, _ := os.ReadFile("fxfetch.go")
	if !strings.Contains(string(fetch), "context.WithTimeout(context.Background(), c.timeout)") {
		t.Error("the FX provider call deadline moved")
	}
}

func TestScheduleDeadlines(t *testing.T) {
	for op, want := range map[scheduleOperation]time.Duration{scheduleERPMappingCheck: 12 * time.Second, scheduleRead: 12 * time.Second, schedulePoll: time.Minute, scheduleTick: 8 * time.Minute, scheduleHTTP: 24 * time.Second, scheduleERPDispatch: 25 * time.Second, 255: 0} {
		if scheduleTimeout(op) != want {
			t.Fatal(op)
		}
	}
	var sim focusSimulation
	sim.tick(time.Time{})
	if !sim.nextPoll.IsZero() {
		t.Fatal("zero tick scheduled work")
	}
}
