package server

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"testing"
)

func TestPortfolioScope(t *testing.T) {
	path := filepath.Join(t.TempDir(), "map.json")
	m, err := portfolioLoad(path)
	if err != nil {
		t.Fatal(err)
	}
	q := portfolioQuery{Profile: "single_enterprise", Month: "2026-02", Page: 1}
	read := func(actor string) portfolioView {
		t.Helper()
		v, e := portfolioRead(q, actor, m)
		if e != nil {
			t.Fatal(e)
		}
		return v
	}
	a := read(SampleAdmin)
	b := read(SampleAdmin2)
	c := read(SampleAdmin3)
	if a.Total != 48 || b.Total != 6 || c.Total != 1 || c.Rows[0].ID != "T01" || c.Summary.Cost >= b.Summary.Cost || b.Summary.Cost >= a.Summary.Cost {
		t.Fatal("hierarchy")
	}
	change := portfolioUpdate{1, q.Month, "W01", "T04"}
	for _, actor := range []string{SampleAdmin2, SampleAdmin3} {
		if portfolioSave(path, m, change, actor) != errPortfolioDenied {
			t.Fatal(actor)
		}
		for _, blocked := range []portfolioQuery{{Profile: "msp", Month: q.Month, Page: 1}, {Profile: q.Profile, Month: q.Month, Page: 1, ID: "T04"}, {Profile: q.Profile, Month: q.Month, Page: 1, Scope: "Engineering"}} {
			if _, e := portfolioRead(blocked, actor, m); e != errPortfolioDenied {
				t.Fatal("cross-scope read")
			}
		}
	}
	if portfolioSave(path, m, portfolioUpdate{1, "2026-01", "W01", "T04"}, SampleAdmin) == nil {
		t.Fatal("closed")
	}
	if e := portfolioSave(path, m, change, SampleAdmin); e != nil {
		t.Fatal(e)
	}
	m, err = portfolioLoad(path)
	if err != nil || portfolioSave(path, m, change, SampleAdmin) != errSimulationConflict {
		t.Fatal("revision")
	}
	after := read(SampleAdmin)
	if a.Summary != after.Summary || read(SampleAdmin3).Summary.Cost != c.Summary.Cost-a.Assignments[0].Cost {
		t.Fatal("conservation")
	}
	for _, scope := range []portfolioView{after, read(SampleAdmin2), read(SampleAdmin3)} {
		for _, list := range [][]portfolioService{scope.Assignments, scope.Providers} {
			var total portfolioMoney
			for _, line := range list {
				total.add(line.portfolioMoney)
			}
			if total.Cost != scope.Summary.Cost || total.Prior != scope.Summary.Prior {
				t.Fatal("assignment month")
			}
		}
	}
	for _, team := range []string{"T12", "T13"} {
		input := `{"Workspace":"sample-workspace","Revision":2,"Owners":["` + team + `","","","","","","","","","","","","","","","","",""]}`
		if e := os.WriteFile(path, []byte(input), 0600); e != nil {
			t.Fatal(e)
		}
		if _, e := portfolioLoad(path); (e == nil) != (team == "T12") {
			t.Fatal("legacy owner", team)
		}
	}
	for _, broken := range []string{`{"Workspace":"sample-workspace","Revision":3,"Owners":["T02"]}`, `{"Revision":3,"Owners":[]}`} {
		if os.WriteFile(path, []byte(broken), 0600) != nil {
			t.Fatal("write")
		}
		if _, e := portfolioLoad(path); e == nil {
			t.Fatal("truncated map")
		}
	}
	q.Month = "2026-01"
	if read(SampleAdmin).Summary.Cost != a.Summary.Prior {
		t.Fatal("history")
	}
}
func TestPortfolioMonths(t *testing.T) {
	for _, profile := range portfolioProfiles {
		var prior int64
		for _, month := range portfolioPeriods {
			q := portfolioQuery{Profile: profile, Month: month, Page: 1, Sort: "id"}
			seen := map[string]bool{}
			var total portfolioMoney
			for {
				v, e := portfolioRead(q, SampleAdmin, portfolioMapping{})
				if e != nil || len(v.Rows) > v.Size || profile == "msp" && v.Size != 20 || v.Summary.Prior != prior {
					t.Fatal(q, e)
				}
				for _, r := range v.Rows {
					if seen[r.ID] || r.Charge != r.Cost+r.Margin || r.Cost <= 0 {
						t.Fatal(r.ID)
					}
					seen[r.ID] = true
					total.add(r.portfolioMoney)
				}
				if len(seen) >= v.Total {
					if total != v.Summary || profile == "msp" && len(seen) != 1000 {
						t.Fatal("sum")
					}
					prior = total.Cost
					break
				}
				q.Page++
			}
		}
	}
}
func TestPortfolioBoundary(t *testing.T) {
	f := setupDemo(t, SeedSample, true).demoReady()
	for i, login := range demoLogins() {
		pass := f.demoAccounts().body["accounts"].([]any)[i].(map[string]any)["password"].(string)
		pre := f.pre()
		res := f.do("POST", "/api/v1/auth/login", loginBodyFor(login, pass), func(r *http.Request) {
			r.AddCookie(pre)
			r.Header.Set(clientHeader, ConsoleClient)
			r.Header.Set("Content-Type", "application/json")
			r.Header.Set(csrfHeader, pre.Value)
			r.Header.Set("Sec-Fetch-Site", "same-origin")
		})
		if res.status != 200 {
			t.Fatal(res.status)
		}
		a := actor{}
		for _, c := range readCookies(res.header) {
			if c.Name == CookieName {
				a = actor{c, res.body["csrf_token"].(string)}
			}
		}
		get := func(path, profile, token string) int {
			return f.do("GET", fmt.Sprintf("/api/v1/demo/%s?profile=%s&month=2026-02", path, profile), "", func(r *http.Request) {
				r.AddCookie(a.cookie)
				r.Header.Set(clientHeader, ConsoleClient)
				r.Header.Set(csrfHeader, token)
			}).status
		}
		for _, path := range []string{"portfolio", "focus-schedule/query"} {
			if get(path, "single_enterprise", a.csrf) != 200 || get(path, "single_enterprise", "wrong") != 403 || i != 0 && get(path, "msp", a.csrf) != 403 {
				t.Fatal("scope", path, i)
			}
		}
	}
}

func TestPortfolioAnalysis(t *testing.T) {
	for _, p := range portfolioProfiles {
		for _, actor := range []string{SampleAdmin, SampleAdmin2, SampleAdmin3} {
			if p != "single_enterprise" && actor != SampleAdmin {
				continue
			}
			var prev int64
			for j, m := range portfolioPeriods {
				v, e := portfolioRead(portfolioQuery{Profile: p, Month: m, Page: 1}, actor, portfolioMapping{})
				if e != nil {
					t.Fatal(p, m, e)
				}
				a := v.Analysis
				if len(a.History) != j+1 || a.History[j].Cost != v.Summary.Cost || (j == 0) != (a.PreviousForecast == nil) || j > 0 && *a.PreviousForecast != prev {
					t.Fatal("forecast", p, m, actor)
				}
				prev = a.Forecast.Cost
				if j == 3 && (a.Forecast.Month != "2026-03" || prev != int64((int64(a.History[1].Cost+a.History[2].Cost+a.History[3].Cost)*31+45)/90)) {
					t.Fatal("day normalization")
				}
				var sum int64
				for _, x := range a.TagStatus {
					sum += x.Cost
				}
				if sum != v.Summary.Cost {
					t.Fatal("tag partition")
				}
				var untagged int64
				for _, x := range a.Untagged {
					untagged += x.Cost
				}
				if untagged != a.TagStatus["empty"].Cost {
					t.Fatal("empty tags drilldown")
				}
				sum = 0
				for _, x := range a.Usage {
					sum += x.BilledCost
				}
				if sum != a.AI+a.Unattributed || a.Categories["pending"].Cost != a.Unattributed || sum > v.Summary.Cost {
					t.Fatal("AI")
				}
				for _, x := range a.GPU {
					if x.ConsumedQuantity <= 0 || int64(x.BilledCost)%x.ConsumedQuantity != 0 || x.ResourceId == "" {
						t.Fatal("GPU rate")
					}
				}
				if actor == SampleAdmin && p == "single_enterprise" && (len(v.Assignments) != 96 || len(a.Categories) != 6 || len(a.TagStatus) != 3) {
					t.Fatal("coverage", m, a.Categories, a.TagStatus)
				}
				t.Log(p, actor, m, v.Summary.Cost, a.AI, len(a.GPU), a.TagStatus["empty"], prev)
			}
		}
	}
	for _, m := range []string{"2025-10", "2026-03", ""} {
		if _, err := portfolioRead(portfolioQuery{Profile: "msp", Page: 1, Month: m}, SampleAdmin, portfolioMapping{}); err == nil {
			t.Fatal("invalid period")
		}
	}
}
