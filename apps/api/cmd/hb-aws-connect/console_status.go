package main

import (
	"encoding/json"
	"io"
	"net/http"
	"path/filepath"
	"reflect"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/focusread"
)

var ownerReader = &http.Client{Transport: &http.Transport{}, Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

type monthEntry struct {
	Period string                  `json:"period"`
	State  string                  `json:"state"`
	Costs  *focusread.ConsoleCosts `json:"aws_costs,omitempty"`
}

type connectionState struct {
	AccountSuffix string    `json:"accountSuffix"`
	Region        string    `json:"region"`
	State         string    `json:"state"`
	Period        string    `json:"period"`
	Checked       time.Time `json:"checked"`
	Files         int       `json:"files"`
	Rows          int64     `json:"rows"`
	Revision      int       `json:"revision"`
}

func (o *operator) connectionStatus(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	refuse := func(code int) { w.WriteHeader(code); io.WriteString(w, "{}") }
	if !o.a.console || len(o.a.account) != 12 || r.Method != http.MethodGet || r.URL.RawQuery != "" || r.Header.Get("Sec-Fetch-Site") != "same-origin" || r.Header.Get("X-HB-Local-Client") != "1" || r.Header.Get("X-CSRF-Token") == "" {
		refuse(403)
		return
	}
	req, e := http.NewRequestWithContext(r.Context(), http.MethodGet, "http://127.0.0.1:8863/api/owner/costs", nil)
	if e != nil {
		refuse(503)
		return
	}
	for _, name := range []string{"hb_owner", "hb_session"} {
		c, err := r.Cookie(name)
		if err != nil || c.Value == "" {
			refuse(403)
			return
		}
		req.AddCookie(c)
	}
	for _, name := range []string{"Sec-Fetch-Site", "X-HB-Local-Client", "X-CSRF-Token"} {
		req.Header.Set(name, r.Header.Get(name))
	}
	resp, e := ownerReader.Do(req)
	if e != nil {
		refuse(503)
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode == 403 || resp.StatusCode == 401 {
		refuse(403)
		return
	}
	var verified struct {
		Classification string
		Costs          focusread.ConsoleCosts `json:"aws_costs"`
	}
	if resp.StatusCode != 200 || json.NewDecoder(io.LimitReader(resp.Body, 128<<10)).Decode(&verified) != nil || verified.Classification != "verified-aws-month" {
		refuse(503)
		return
	}
	local, e := focusread.ReadConsole(filepath.Join(o.a.root, "console"), "workspace", o.a.account, time.Now())
	if e != nil || !reflect.DeepEqual(local, verified.Costs) {
		refuse(503)
		return
	}
	o.mu.Lock()
	last, busy := o.last, o.busy
	o.mu.Unlock()
	if last.State != "received" || last.delivery == nil || last.delivery.req.Period != local.Period || last.delivery.req.SubAccountID != o.a.account || last.Revision != local.Revision || last.Rows != local.Rows || last.Files < 1 {
		refuse(503)
		return
	}
	if r.URL.Path == "/api/owner/months" {
		if !last.delivery.at.Equal(local.Checked) {
			refuse(503)
			return
		}
		months := append([]monthEntry{{local.Period, "received", &local}}, last.history...)
		json.NewEncoder(w).Encode(object{"classification": "verified-aws-months", "financial_authority": false, "months": months})
		return
	}
	state := "received"
	if busy {
		state = "checking"
	}
	json.NewEncoder(w).Encode(connectionState{o.a.account[8:], region, state, local.Period, local.Checked, last.Files, last.Rows, last.Revision})
}
