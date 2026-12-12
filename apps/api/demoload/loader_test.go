package demoload

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func fakeAPI(t *testing.T, h http.HandlerFunc) *api {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	base, _ := url.Parse(srv.URL)
	return newAPI(base, srv.Client())
}

func earlierStart(t *testing.T, requests []string, cycles ...string) (*loader, *[]string) {
	t.Helper()
	data, err := BuildDataset(goldenDay)
	if err != nil {
		t.Fatal(err)
	}
	a := fakeAPI(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasPrefix(r.URL.Path, "/api/v1/closing/cycles/"):
			if !slices.Contains(cycles, strings.TrimPrefix(r.URL.Path, "/api/v1/closing/cycles/")) {
				w.WriteHeader(http.StatusNotFound)
				w.Write([]byte(`{"code":"not_found"}`))
				return
			}
			w.Write([]byte(`{"id":"x"}`))
		case strings.HasPrefix(r.URL.Path, "/api/v1/normalization/runs/"):
			w.Write([]byte(`{"run_id":"x"}`))
		case r.URL.Path == "/api/approval-review" && r.URL.Query().Get("view") != "history":
			w.WriteHeader(http.StatusUnprocessableEntity)
			w.Write([]byte(`{"code":"invalid_request"}`))
		case r.URL.Path == "/api/approval-review":
			records := []map[string]string{}
			for _, id := range requests {
				if strings.Contains(id, r.URL.Query().Get("q")) {
					records = append(records, map[string]string{"id": id})
				}
			}
			json.NewEncoder(w).Encode(map[string]any{"records": records})
		default:
			http.NotFound(w, r)
		}
	})
	steps := &[]string{}
	l := &loader{data: data, admin: &user{api: a}, step: func(status, text string) { *steps = append(*steps, status+" "+text) }}
	return l, steps
}

func TestAnEarlierLoadIsFinishedOnlyWhenItsLastChargeRequestAndClosingCycleExist(t *testing.T) {
	l, steps := earlierStart(t, nil)
	last := l.lastRequest()
	if last != "demo-2027-01-media-vsphere-charge" {
		t.Fatalf("last request %s", last)
	}
	if err := l.loadedBefore(); !errors.Is(err, ErrPartlyLoaded) || len(*steps) != 1 || !strings.Contains((*steps)[0], "partly loaded") || !strings.Contains((*steps)[0], last) {
		t.Fatalf("%v %v", err, *steps)
	}
	l, steps = earlierStart(t, []string{"focus-2027-01-charge", last})
	if err := l.loadedBefore(); !errors.Is(err, ErrPartlyLoaded) || len(*steps) != 1 || !strings.Contains((*steps)[0], "closing cycle bill-run-2027-01") {
		t.Fatalf("%v %v", err, *steps)
	}
	l, steps = earlierStart(t, []string{"focus-2027-01-charge", last}, "bill-run-2027-01")
	if err := l.loadedBefore(); !errors.Is(err, ErrAlreadyLoaded) || len(*steps) != 1 || !strings.Contains((*steps)[0], "already loaded") {
		t.Fatalf("%v %v", err, *steps)
	}
}

func TestACallAfterTheTimeBudgetEndsStopsWithTheBudgetError(t *testing.T) {
	var calls atomic.Int32
	a := fakeAPI(t, func(w http.ResponseWriter, r *http.Request) { calls.Add(1); w.Write([]byte(`{}`)) })
	ctx, cancel := context.WithTimeoutCause(context.Background(), time.Nanosecond, ErrOverBudget)
	defer cancel()
	<-ctx.Done()
	a.ctx = ctx
	if _, err := (&user{api: a}).get("/api/v1/session"); !errors.Is(err, ErrOverBudget) || calls.Load() != 0 {
		t.Fatalf("%v after %d calls", err, calls.Load())
	}
	if !strings.Contains(ErrOverBudget.Error(), "2m0s") {
		t.Fatalf("budget text %q", ErrOverBudget)
	}
}

func TestARateLimitedCallIsRetriedAtMostThirtyTimes(t *testing.T) {
	var calls atomic.Int32
	a := fakeAPI(t, func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.WriteHeader(http.StatusTooManyRequests)
		w.Write([]byte(`{"code":"rate_limited","retry_after_ms":5000}`))
	})
	var waited time.Duration
	a.pause = func(d time.Duration) { waited += d }
	got, err := (&user{api: a}).read("normalization.normalization_run", "t", nil)
	if err != nil || got.Code != rateLimited || calls.Load() != limitedTries+1 || limitedTries != 30 || waited != 30*time.Second {
		t.Fatalf("%v %v after %d calls, waited %s", got.Code, err, calls.Load(), waited)
	}
}
