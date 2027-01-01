package main

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/myblueton-sw/hybrid_billing/modules/focusread"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"time"
)

const workPath = "/api/owner/work"
const workOrigin = "http://127.0.0.1:5200"
const workAddress = "127.0.0.1:5282"

func proof(data, primary string) func(string, string, string) bool {
	return func(owner, session, csrf string) bool {
		req, _ := http.NewRequest("GET", "http://127.0.0.1:8863/api/owner/costs", nil)
		req.AddCookie(&http.Cookie{Name: "hb_owner", Value: owner})
		req.AddCookie(&http.Cookie{Name: "hb_session", Value: session})
		req.Header.Set("Sec-Fetch-Site", "same-origin")
		req.Header.Set("X-HB-Local-Client", "1")
		req.Header.Set("X-CSRF-Token", csrf)
		res, e := ownerReader.Do(req)
		if e != nil {
			return false
		}
		defer res.Body.Close()
		var v struct {
			Classification string
			Costs          focusread.ConsoleCosts `json:"aws_costs"`
		}
		if res.StatusCode != 200 || json.NewDecoder(io.LimitReader(res.Body, 128<<10)).Decode(&v) != nil || v.Classification != "verified-aws-month" {
			return false
		}
		local, e := focusread.ReadConsole(data, "workspace", primary, time.Now())
		return e == nil && reflect.DeepEqual(v.Costs, local)
	}
}
func runWorkspace(args []string) {
	if len(args) != 1 || !regexp.MustCompile(`^[0-9]{12}$`).MatchString(args[0]) {
		fmt.Fprintln(os.Stderr, "workspace requires primary AWS account")
		os.Exit(2)
	}
	home, e := os.UserHomeDir()
	if e != nil {
		panic("home unavailable")
	}
	root := filepath.Join(home, ".hybrid-billing-aws")
	data := filepath.Join(root, "console")
	if protectDir(root) != nil || protectDir(data) != nil {
		panic("unsafe root")
	}
	binding := hashBytes([]byte(data + "|workspace|" + args[0]))
	listener, e := net.Listen("tcp", workAddress)
	if e != nil {
		panic("workspace listener unavailable")
	}
	w, e := openWorkspace(filepath.Join(root, "workspace-"+binding), args[0], binding)
	if e != nil {
		panic("private storage unavailable")
	}
	w.check = proof(data, args[0])
	w.poll = func(s subscription, t time.Time) (cloudMonth, error) { return collectSubscription(w.primary, s, t) }
	go w.schedule(context.Background())
	srv := http.Server{Handler: w, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 12 * time.Second, WriteTimeout: 100 * time.Second, IdleTimeout: 60 * time.Second}
	fmt.Println("Private workspace ready")
	if srv.Serve(listener) != nil {
		panic("workspace stopped")
	}
}
func (w *workspace) state(now time.Time) object {
	b := w.db.Book
	b.Invites = append([]inviteRecord{}, b.Invites...)
	for i, x := range b.Invites {
		if x.State != "revoked" && !x.Until.After(now) {
			b.Invites[i].State = "expired"
		}
	}
	sources := []object{}
	for _, s := range w.db.Sources {
		state := s.State
		if w.collecting[s.ID] && state != "paused" {
			state = "checking"
		}
		stats := object{"id": s.ID, "provider": s.Config.Provider, "label": s.Config.Label, "state": state, "checked": s.Checked, "next": s.Next}
		if n := len(s.History); n > 0 {
			x := s.History[n-1]
			stats["period"] = x.Period
			stats["rows"] = x.Rows
			stats["received"] = x.At
		}
		sources = append(sources, stats)
	}
	return object{"book": b, "sources": sources}
}
func send(w http.ResponseWriter, status int, v any) {
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}
func (w *workspace) ServeHTTP(out http.ResponseWriter, r *http.Request) {
	h := out.Header()
	h.Set("Cache-Control", "no-store")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("Content-Type", "application/json")
	deny := func() { send(out, 403, object{"error": "denied"}) }
	if r.Host != workAddress || r.URL.RawQuery != "" {
		deny()
		return
	}
	if r.URL.Path == workPath+"/view" && r.Method == "GET" {
		viewerPage(out)
		return
	}
	if r.Header.Get("Sec-Fetch-Site") != "same-origin" || r.Header.Get("X-HB-Local-Client") != "1" || r.Method != "POST" || r.Header.Get("Origin") != workOrigin || r.Header.Get("Content-Type") != "application/json" {
		deny()
		return
	}
	var a action
	if !decodeAction(http.MaxBytesReader(out, r.Body, 8192), &a) {
		send(out, 400, object{"error": "invalid"})
		return
	}
	if r.URL.Path == workPath+"/view" {
		w.viewer(out, r, a)
		return
	}
	owner, e := r.Cookie("hb_owner")
	session, err := r.Cookie("hb_session")
	csrf := r.Header.Get("X-CSRF-Token")
	if r.URL.Path != workPath || e != nil || err != nil || csrf == "" || !w.check(owner.Value, session.Value, csrf) {
		deny()
		return
	}
	if a.Op == "discover" {
		ctx, cancel := context.WithTimeout(r.Context(), 65*time.Second)
		defer cancel()
		candidates, e := discoverSources(ctx, a.Provider, w.primary)
		if e != nil {
			send(out, 422, object{"error": statusCode(e)})
			return
		}
		if !w.check(owner.Value, session.Value, csrf) {
			deny()
			return
		}
		w.mu.Lock()
		defer w.mu.Unlock()
		if w.fenced {
			deny()
			return
		}
		now := time.Now().UTC()
		for id, c := range w.choices {
			if !c.Expires.After(now) {
				delete(w.choices, id)
			}
		}
		var choices []object
		for _, c := range candidates {
			if len(w.choices) >= 1024 {
				break
			}
			c.Expires = now.Add(10 * time.Minute)
			id := nonce()
			w.choices[id] = c
			choices = append(choices, object{"id": id, "label": c.Label})
		}
		send(out, 200, object{"choices": choices})
		return
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.fenced {
		deny()
		return
	}
	now := time.Now().UTC()
	switch a.Op {
	case "show", "service", "assign", "withdraw", "settlement", "settle":
		handle := w.show
		if a.Op == "settlement" || a.Op == "settle" {
			handle = w.settle
		}
		result, code := handle(a, now)
		if code != "" {
			send(out, 409, object{"error": code})
		} else {
			send(out, 200, result)
		}
		return
	}
	if a.Op == "results" {
		lines, e := w.results(a.ID)
		if e != nil {
			send(out, 404, object{"error": "unavailable"})
			return
		}
		send(out, 200, object{"lines": lines})
		return
	}
	if a.Op == "read" {
		send(out, 200, w.state(now))
		return
	}
	secret, code := w.apply(a, now)
	if code != "" {
		send(out, 409, object{"error": code})
		return
	}
	answer := w.state(now)
	if secret != "" {
		answer["link"] = workPath + "/view#" + secret
	}
	send(out, 200, answer)
}
func (w *workspace) viewer(out http.ResponseWriter, r *http.Request, a action) {
	deny := func() { send(out, 403, object{"error": "denied"}) }
	if _, e := r.Cookie("hb_owner"); e == nil {
		deny()
		return
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.fenced {
		deny()
		return
	}
	now := time.Now().UTC()
	if a.Op == "accept" && len(a.ID) == 43 {
		d := w.clone()
		for i, invite := range d.Book.Invites {
			if invite.State != "pending" || !invite.Until.After(now) || d.Digests[invite.ID] != hashBytes([]byte(a.ID)) {
				continue
			}
			token := nonce()
			d.Digests[invite.ID] = hashBytes([]byte(token))
			d.Book.Invites[i].State = "accepted"
			d.Book.Invites[i].Until = now.Add(8 * time.Hour)
			d.Book.Revision++
			if w.commit(d) != nil {
				deny()
				return
			}
			http.SetCookie(out, &http.Cookie{Name: "hb_view", Value: token, Path: workPath + "/view", HttpOnly: true, SameSite: http.SameSiteStrictMode, MaxAge: 28800})
			send(out, 200, object{"accepted": true})
			return
		}
	}
	c, e := r.Cookie("hb_view")
	if e != nil || a.Op != "view" {
		deny()
		return
	}
	for _, invite := range w.db.Book.Invites {
		if invite.State != "accepted" || !invite.Until.After(now) || w.db.Digests[invite.ID] != hashBytes([]byte(c.Value)) {
			continue
		}
		for _, draft := range w.db.Book.Drafts {
			if draft.ID != invite.Draft {
				continue
			}
			for _, contract := range w.db.Book.Contracts {
				if contract.ID != draft.Contract {
					continue
				}
				for _, p := range w.db.Book.Customers {
					if p.ID == contract.Customer {
						send(out, 200, object{"name": p.Name, "alias": p.Alias, "contract": contract.Name, "period": draft.Period, "currency": contract.Currency, "price": contract.Price})
						return
					}
				}
			}
		}
	}
	deny()
}
func viewerPage(out http.ResponseWriter) {
	n := nonce()
	out.Header().Set("Content-Type", "text/html; charset=utf-8")
	out.Header().Set("Content-Security-Policy", "default-src 'none'; script-src 'nonce-"+n+"'; style-src 'nonce-"+n+"'; connect-src 'self'; frame-ancestors 'none'; base-uri 'none'")
	io.WriteString(out, `<!doctype html><html lang="ko"><meta name="viewport" content="width=device-width, initial-scale=1"><title>Hybrid Billing</title><style nonce="`+n+`">body{font:16px/1.6 system-ui;margin:5vw;color:#142739;background:#f5f7fa}main{background:white;padding:24px;border:1px solid #dae2eb;overflow-wrap:anywhere}h1{font-size:24px}button{font:inherit;background:#14569f;color:white;border:0;padding:9px 16px;border-radius:6px}</style><main><b>Hybrid Billing</b><h1></h1><p role="status"></p><button hidden></button></main><script nonce="`+n+`">
const lang=navigator.language.slice(0,2),t=(ko,en,ar)=>lang==='ko'?ko:lang==='ar'?ar:en;
document.documentElement.lang=t('ko','en','ar');document.documentElement.dir=lang==='ar'?'rtl':'ltr';
const key=location.hash.slice(1),msg=document.querySelector('p'),btn=document.querySelector('button');
history.replaceState(null,'',location.pathname);
document.querySelector('h1').textContent=t('청구서 초안 · 읽기 전용','Invoice draft · Read only','مسودة فاتورة · للقراءة فقط');
async function call(op,id){const r=await fetch(location.pathname,{method:'POST',headers:{'Content-Type':'application/json','X-HB-Local-Client':'1'},body:JSON.stringify({op,id})});if(!r.ok)throw Error();return r.json()}
async function show(accept){try{if(accept)await call('accept',key);const d=await call('view');btn.hidden=true;msg.textContent=[d.name,d.alias,d.contract,d.period,d.currency+' '+d.price,t('미발행 · 세금 미계산','Unissued · tax not calculated','غير صادرة · لم تُحسب الضريبة')].filter(Boolean).join(' · ')}catch{msg.textContent=t('다른 브라우저 프로필에서 유효한 초대 링크를 여세요.','Open a valid invitation in a separate browser profile.','افتح دعوة صالحة في ملف متصفح منفصل.')}}
if(key){msg.textContent=t('수락하면 이 브라우저에서 8시간 동안 초안 한 건을 볼 수 있습니다.','Accept to view one draft in this browser for eight hours.','اقبل لعرض مسودة واحدة لثماني ساعات.');btn.hidden=false;btn.textContent=t('초대 수락','Accept invitation','قبول الدعوة');btn.onclick=()=>show(true)}else show(false)
</script></html>`)
}
