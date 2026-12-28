package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"path/filepath"
	"regexp"

	"github.com/myblueton-sw/hybrid_billing/modules/appendjournal"
	"github.com/myblueton-sw/hybrid_billing/modules/focusread"
	"github.com/myblueton-sw/hybrid_billing/packages/primitives/decimal"
)

type snapshot struct {
	Account, Month, Manifest, Content, Currency, Amount string
	Revision                                            int
	Rows                                                int64
}

var invalidSnapshot = errors.New("internal month not verified")

func checkpointOf(d *delivery, rows []focusread.ServiceCost) (snapshot, error) {
	var x snapshot
	if d == nil || d.req.SubAccountID == "" || d.result.Rows < 1 {
		return x, invalidSnapshot
	}
	for _, r := range rows {
		if !r.Total {
			continue
		}
		if x.Currency != "" || len(r.Currency) != 3 {
			return snapshot{}, invalidSnapshot
		}
		if _, err := decimal.Parse(money, r.Amount); err != nil {
			return snapshot{}, invalidSnapshot
		}
		b, _ := json.Marshal(d.result.Files)
		sum := sha256.Sum256(b)
		x = snapshot{focusread.LogID(d.req.LogKey, d.req.SubAccountID), d.req.Period, d.result.Manifest, hex.EncodeToString(sum[:]), r.Currency, r.Amount, d.result.Revision, d.result.Rows}
	}
	if x.Currency == "" {
		return snapshot{}, invalidSnapshot
	}
	return x, nil
}

var accountKey = regexp.MustCompile("^acct:[a-f0-9]{12}$")

func validMonth(x snapshot) bool {
	_, a := hex.DecodeString(x.Manifest)
	_, b := hex.DecodeString(x.Content)
	_, e := decimal.Parse(money, x.Amount)
	return a == nil && b == nil && e == nil && accountKey.MatchString(x.Account) && isoUnit.MatchString(x.Currency) && len(x.Content) == 64 && x.Revision >= 1 && len(x.Manifest) == 64 && x.Rows > 0 && focusread.CheckPeriod(x.Month) == nil
}
func recordMonth(root string, x snapshot, save bool) (string, error) {
	if !filepath.IsAbs(root) || !validMonth(x) {
		return "", invalidSnapshot
	}
	j, items, err := appendjournal.Open(appendjournal.Options{Dir: filepath.Join(root, "internal-costs"), Name: "months", MaxBytes: 32 << 20})
	if err != nil {
		return "", err
	}
	defer j.Close()
	var latest snapshot
	for _, item := range items {
		var prior snapshot
		if item.Kind != "unassigned" || json.Unmarshal(item.Body, &prior) != nil || !validMonth(prior) {
			return "", invalidSnapshot
		}
		if prior.Month != x.Month || prior.Account != x.Account || prior.Currency != x.Currency {
			continue
		}
		if prior.Revision <= latest.Revision {
			return "", invalidSnapshot
		}
		latest = prior
	}
	if latest == x {
		return "existing", nil
	}
	if latest.Revision >= x.Revision {
		return "", invalidSnapshot
	}
	if !save {
		return "preview", nil
	}
	if err = j.Append("unassigned", x); err != nil {
		return "", err
	}
	return "saved", nil
}

const checkpointControl = `<p><label><input type="checkbox" name="save" value="1" style="display:inline;width:auto"> {{if eq .Lang "ko"}}월 원가를 계약 미배정으로 저장{{else if eq .Lang "ar"}}حفظ التكلفة الشهرية دون إسنادها إلى عقد{{else}}Save monthly cost as unassigned{{end}}</label></p>`
const checkpointView = `{{if .Checkpoint}}<section id="internal-cost"><h2>{{if eq .Lang "ko"}}내부 청구 내역 · 계약 미배정{{else if eq .Lang "ar"}}تكاليف داخلية غير مخصصة{{else}}Internal charges · Unassigned{{end}}</h2>
{{if eq .Checkpoint "failed"}}<p role="alert">{{.T.Failed}}</p>{{else}}
<p><strong><bdi dir="ltr">{{money .Snapshot.Amount}} {{.Snapshot.Currency}}</bdi></strong></p>
<p role="status">{{if eq .Lang "ko"}}{{if eq .Checkpoint "saved"}}저장 완료{{else if eq .Checkpoint "existing"}}저장된 내역{{else}}저장 전{{end}} · 고객 청구액에서 제외됩니다.{{else if eq .Lang "ar"}}{{if eq .Checkpoint "preview"}}معاينة{{else}}محفوظ{{end}} · لا يدخل في فاتورة العميل.{{else}}{{if eq .Checkpoint "preview"}}Preview{{else}}Saved{{end}} · Excluded from customer billing.{{end}}</p>{{end}}</section>{{end}}`
