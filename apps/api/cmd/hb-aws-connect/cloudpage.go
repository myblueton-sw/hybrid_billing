package main

import (
	"crypto/sha256"
	"encoding/base64"
	"html/template"
	"net/http"
	"strings"
)

var cloudText = map[string]map[string]string{
	"ko": {"install": "CLI 설치", "copy": "복사", "done": "복사됨", "manual": "직접 선택해 복사하세요", "title": "FOCUS 자동 수집", "intro": "기존 내보내기에서 이번 달(UTC) 비용을 한 시간마다 가져옵니다. 원본은 변경하지 않으며 고객에게 청구되지 않습니다.", "off": "수집 꺼짐", "ok": "수집 완료", "busy": "확인 중", "cli": "CLI 설치 필요", "login": "로그인 및 권한 확인", "source": "내보내기 선택 필요", "scope": "계정 또는 원본 확인 필요", "waiting": "첫 데이터 대기 중", "invalid": "파일 또는 조회 결과 확인 필요", "setup": "처음 연결하기", "help": "아래 도구로 로그인하고 FOCUS 내보내기를 준비하세요. 수집기를 다시 시작한 뒤 터미널에서 원본 번호를 한 번 선택하세요. 계정이나 원본이 바뀌면 수집을 중단합니다.", "fee": "저장소 요청 및 BigQuery 조회에 비용이 발생할 수 있습니다. 쿼리당 최대 1 GiB입니다.", "guide": "설정 안내", "refresh": "상태 새로고침", "last": "최근 저장", "rows": "행"},
	"en": {"install": "Install CLI", "copy": "Copy", "done": "Copied", "manual": "Select and copy manually", "title": "Automatic FOCUS collection", "intro": "Read the current UTC month from existing exports every hour. Sources stay unchanged and customers are not billed.", "off": "Off", "ok": "Collected", "busy": "Checking", "cli": "Install CLI", "login": "Check sign-in and permissions", "source": "Select export", "scope": "Check account or source", "waiting": "Waiting for data", "invalid": "Check files or query result", "setup": "First connection", "help": "Sign in with the tools below and prepare a FOCUS export. Restart the collector and select the source number once in the terminal. Collection stops if the account or source changes.", "fee": "Storage requests and BigQuery queries may incur charges. Maximum 1 GiB per query.", "guide": "Setup guide", "refresh": "Refresh status", "last": "Last saved", "rows": "rows"},
	"ar": {"install": "تثبيت الأداة", "copy": "نسخ", "done": "تم النسخ", "manual": "حدد النص وانسخه يدويًا", "title": "جمع FOCUS تلقائيًا", "intro": "تُقرأ بيانات الشهر الحالي بتوقيت UTC كل ساعة من عمليات التصدير القائمة دون تغيير المصدر أو فوترة العملاء.", "off": "متوقف", "ok": "تم الجمع", "busy": "جارٍ التحقق", "cli": "ثبّت أداة الأوامر", "login": "تحقق من تسجيل الدخول والأذونات", "source": "اختر التصدير", "scope": "تحقق من الحساب أو المصدر", "waiting": "بانتظار البيانات", "invalid": "تحقق من الملفات أو نتيجة الاستعلام", "setup": "الاتصال الأول", "help": "سجّل الدخول بالأدوات أدناه وجهّز تصدير FOCUS. أعد تشغيل المجمّع واختر رقم المصدر مرة واحدة في الطرفية. يتوقف الجمع عند تغير الحساب أو المصدر.", "fee": "قد تُفرض رسوم على طلبات التخزين واستعلامات BigQuery. الحد الأقصى 1 GiB لكل استعلام.", "guide": "دليل الإعداد", "refresh": "تحديث الحالة", "last": "آخر حفظ", "rows": "صفوف"},
}

type cloudCard struct {
	Key, Label, Tool, Source, Install, URL string
	Status                                 cloudState
}

func (o *operator) renderClouds(w http.ResponseWriter, lang string) {
	cards := []cloudCard{
		{"azure", "Azure", "az login", "Cost Management / FOCUS CSV", "https://learn.microsoft.com/en-us/cli/azure/install-azure-cli", "https://learn.microsoft.com/en-us/azure/cost-management-billing/costs/tutorial-improved-exports", cloudState{}},
		{"gcp", "Google Cloud", "gcloud auth login", "BigQuery FOCUS", "https://cloud.google.com/sdk/docs/install", "https://docs.cloud.google.com/billing/docs/how-to/export-data-bigquery-focus-setup", cloudState{}},
		{"oci", "Oracle Cloud", "oci setup config", "DEFAULT / FOCUS Reports", "https://docs.oracle.com/en-us/iaas/Content/API/SDKDocs/cliinstall.htm", "https://docs.oracle.com/en-us/iaas/Content/Billing/Tasks/list-cost-usage-report.htm", cloudState{}},
	}
	o.clouds.mu.Lock()
	for i, v := range cards {
		st, ok := o.clouds.states[v.Key]
		if !ok {
			st.State = "off"
		}
		if st.State == "busy" {
			w.Header().Set("Refresh", "5")
		}
		cards[i].Status = st
	}
	o.clouds.mu.Unlock()
	hash := sha256.Sum256([]byte(copyCommands))
	w.Header().Set("Content-Security-Policy", w.Header().Get("Content-Security-Policy")+"; script-src 'sha256-"+base64.StdEncoding.EncodeToString(hash[:])+"'")
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	cloudPage.Execute(w, map[string]any{"Title": cloudText[lang]["title"], "Lang": lang, "T": cloudText[lang], "Cards": cards, "AWS": o.a.account != ""})
}

const copyCommands = `for(const b of document.querySelectorAll(".cmd button"))b.onclick=async()=>{try{await navigator.clipboard.writeText(b.previousElementSibling.textContent);b.textContent=b.dataset.done}catch{b.textContent=b.dataset.manual}setTimeout(()=>b.textContent=b.dataset.copy,2200)}`

var cloudPage = template.Must(template.New("clouds").Parse(strings.Replace(head, " /　 AWS", " /　 FOCUS", 1) + `
<style>article{grid-template-columns:repeat(auto-fit,minmax(min(100%,295px),1fr));margin-block:20px}section{padding:22px}section p{color:#42566b}strong{display:inline-block;padding:4px 10px;background:#edf4fc;font-size:14px}code{display:block;direction:ltr;white-space:normal}nav{display:flex;justify-content:space-between;align-items:center;gap:10px;flex-wrap:wrap}nav a{margin:0}h1{margin:8px 0}article section{display:flex;flex-direction:column;align-items:start;gap:14px}article section a{margin-top:auto}small{font-size:14px}.cmd{display:flex;gap:8px;align-items:center;justify-content:space-between;flex-wrap:wrap;background:#f5f7fa;padding:8px 12px;width:100%}.cmd button{margin:0;min-height:36px;width:auto;font-size:14px;padding:5px 10px}.cmd code{font-size:14px;min-width:0}article section div:last-child{display:flex;flex-wrap:wrap;gap:18px;margin-top:auto}</style>
{{if .AWS}}<a href="/?lang={{.Lang}}">‹ AWS</a>{{end}}
<nav><h1>{{.Title}}</h1><a href="/clouds?lang={{.Lang}}">↻ {{.T.refresh}}</a></nav><p>{{.T.intro}}</p>
<article>{{range .Cards}}<section><h2>{{.Label}}</h2><strong role="status">{{index $.T .Status.State}}</strong>
{{if .Status.Last}}<small>{{$.T.last}} · <bdi>{{.Status.Last}}</bdi><br>{{.Status.Period}} · {{.Status.Rows}} {{$.T.rows}}</small>{{end}}
<span>{{.Source}}</span><div class="cmd"><code>{{.Tool}}</code><button data-done="{{$.T.done}}" data-manual="{{$.T.manual}}" data-copy="{{$.T.copy}}" aria-live="polite">{{$.T.copy}}</button></div><div>{{if ne .Status.State "ok"}}<a href="{{.Install}}" target="_blank" rel="noreferrer">{{$.T.install}} ↗</a>{{end}}<a href="{{.URL}}" target="_blank" rel="noreferrer">{{$.T.guide}} ↗</a></div></section>{{end}}</article>
<section><h2>{{.T.setup}}</h2><p>{{.T.help}}</p><div class="cmd"><code>hb-aws-connect --sync azure,gcp,oci</code><button data-done="{{$.T.done}}" data-manual="{{$.T.manual}}" data-copy="{{$.T.copy}}" aria-live="polite">{{$.T.copy}}</button></div><p>{{.T.fee}}</p></section></main><script>` + copyCommands + `</script></html>`))
