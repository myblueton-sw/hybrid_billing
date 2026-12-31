package main

import (
	"html/template"
	"io"
)

type labels struct{ Title, Scope, Intro, Deploy, Verify, Receive, Start, Check, Busy, Ready, Done, Waiting, Failed, Help, When, Files, Rows, Rev, Locked, Note string }

var messages = map[string]labels{
	"ko": {"AWS 자동 연결", "이 계정만", "FOCUS 1.2 비용 파일을 전용 S3 버킷으로 내보냅니다. 기존 CUR 및 데모 데이터와 분리해 보관합니다.", "CloudFormation 스택 배포", "계정 범위와 S3 읽기 권한 확인", "FOCUS 파일 수집", "스택 배포 및 연결", "수집 상태 확인", "확인 중", "준비됨", "완료", "첫 파일 대기 중", "확인 필요", "AWS 로그인과 스택 이벤트를 확인하세요. 수집 범위나 권한이 일치하지 않으면 가져오지 않습니다.", "마지막 확인", "파일", "행", "버전", "관리자가 배포를 허용한 뒤 다시 열어 주세요.", "전용 버킷, 비용 내보내기와 읽기 전용 IAM 역할을 만듭니다. S3 저장 및 요청 비용이 발생할 수 있습니다."},
	"en": {"Connect AWS automatically", "This account only", "Export FOCUS 1.2 cost files to a dedicated S3 bucket. Existing CUR and demo data stay separate.", "Deploy CloudFormation stack", "Verify scope and S3 read access", "Collect FOCUS files", "Deploy and connect", "Check collection", "Checking", "Ready", "Done", "Waiting for first file", "Needs attention", "Check AWS sign-in and stack events. Collection stops if scope or permissions do not match.", "Last check", "Files", "Rows", "Revision", "Ask the operator to enable deployment.", "Creates a dedicated bucket, data export and read-only IAM role. S3 storage and requests may incur charges."},
	"ar": {"ربط AWS تلقائيًا", "هذا الحساب فقط", "تُصدّر ملفات تكلفة FOCUS 1.2 إلى حاوية S3 مخصصة. تبقى ملفات CUR والبيانات التجريبية منفصلة.", "نشر مكدس CloudFormation", "التحقق من النطاق وإذن القراءة من S3", "جمع ملفات FOCUS", "النشر والربط", "تحقق من الجمع", "جارٍ التحقق", "جاهز", "اكتمل", "بانتظار أول ملف", "بحاجة إلى مراجعة", "تحقق من تسجيل الدخول وأحداث المكدس. يتوقف الجمع عند اختلاف النطاق أو الصلاحيات.", "آخر تحقق", "الملفات", "الصفوف", "الإصدار", "اطلب من المشغّل السماح بالنشر.", "يتم إنشاء حاوية وتصدير ودور IAM للقراءة فقط. قد تُطبق رسوم التخزين والطلبات في S3."},
}

func render(w io.Writer, lang, account string, s status, busy, allowed, viewing bool) {
	t := messages[lang]
	stages := []string{"—", "—", "—"}
	switch s.State {
	case "ready":
		stages[0] = t.Ready
	case "creating", "":
		stages[0] = t.Busy
	case "waiting":
		stages = []string{t.Done, t.Done, t.Waiting}
	case "received":
		stages = []string{t.Done, t.Done, t.Done}
	}
	data := object{"Viewing": viewing, "F": flow[lang], "Valid": s.delivery != nil, "Title": t.Title, "T": t, "S": s, "Lang": lang, "ID": account[len(account)-4:], "Stages": stages, "Busy": busy || s.State == "creating" || s.State == "", "Allowed": allowed}
	page.Execute(w, data)
}

const head = `<!doctype html><html lang="{{.Lang}}" {{if eq .Lang "ar"}}dir="rtl"{{end}}><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>{{if .Title}}{{.Title}}{{else}}{{.F.Explorer}}{{end}} · Hybrid Billing</title>
<style>
*{box-sizing:border-box}body{margin:0;background:#f5f7fa;color:#12263b;font:15px/1.6 system-ui,sans-serif;word-break:keep-all;overflow-wrap:anywhere}header{background:#102235;color:white;padding:14px 4%;font-weight:700}main{margin:3% 4%}h1{font-size:26px}h2{font-size:18px;margin:0}section{background:white;border-radius:0;border:1px solid #dce3eb;padding:clamp(16px,3vw,32px)}article{display:grid;grid-template-columns:minmax(0,7fr) minmax(0,5fr);gap:20px}ol{padding:0;list-style-position:inside;margin:0}li{padding:17px 0;border-bottom:1px solid #dee5ec;font-weight:600}li span{float:inline-end;color:#065daf}li:after{display:block;content:"";clear:both}li::marker{color:#065daf}p,small{color:#465969;max-width:65ch}small{display:block;margin-top:18px}button{background:#075ead;color:white;border:none;border-radius:0;font:inherit;font-weight:600;min-height:42px;padding:8px 20px;cursor:pointer}button:hover{background:#004780}strong{color:#095daa}form{margin-top:16px}@media(max-width:800px){article{grid-template-columns:1fr}button{width:100%}li span{margin-inline-start:12px}}
table{width:100%;border-collapse:collapse;text-align:start;font-variant-numeric:tabular-nums}th,td{padding:12px;text-align:start;border-bottom:1px solid #dee5ec}tr:has(th){background:#f5f7fa;font-weight:650}tr>:last-child{text-align:end}a,summary{color:#075ead;font-weight:600;cursor:pointer}summary{padding:12px 0}details{margin-top:16px;border-top:1px solid #dee5ec}.hold{font-weight:700;color:#794500;background:#fff5df;padding:8px 12px}li b{float:inline-end;color:#465969}a{display:inline-block;margin-top:12px}
input,textarea{display:block;width:100%;font:inherit;padding:8px;border:1px solid #8292a3;background:white;color:inherit}label{display:block;margin:12px 0;font-weight:600}section{min-width:0}form{max-width:44rem}article{margin-top:14px}button{margin-top:10px}@media(max-width:600px){td,th{padding:8px 4px}table{font-size:14px}}
.different{color:#a23514}.result{align-items:start}</style><header>Hybrid Billing　 /　 AWS</header><main>`

var page = template.Must(template.New("operator").Parse(head + `<a href="/clouds?lang={{.Lang}}">Azure · Google Cloud · OCI →</a><h1>{{.T.Title}}</h1><article><section><h2><bdi>AWS · •••• {{.ID}}</bdi>　{{.T.Scope}}</h2><p>{{.T.Intro}}</p>
<ol><li><span>{{index .Stages 0}}</span>{{.T.Deploy}}</li><li><span>{{index .Stages 1}}</span>{{.T.Verify}}</li><li><span>{{index .Stages 2}}</span>{{.T.Receive}}</li></ol>{{if or (eq .S.State "waiting") (eq .S.State "received")}}<p><strong>{{if .Valid}}{{.T.Done}}{{else if eq .S.State "received"}}{{.T.Failed}}{{else}}{{.F.Pending}}{{end}}</strong> · {{.F.Explorer}}</p><p>{{.F.Held}} · {{.F.Billing}}</p>{{end}}
{{if .S.When}}<small>{{.T.When}}　<bdi>{{.S.When}}</bdi></small>{{end}}</section>
<section><h2>FOCUS 1.2 · CSV.gz</h2><small>us-east-1 · S3 · SSE-S3</small>
{{if eq .S.State "approval"}}<p role="status">{{if eq .Lang "ko"}}관리자 터미널에서 2분 안에 배포를 승인하세요. 승인 전에는 AWS 리소스를 만들지 않습니다.{{else if eq .Lang "ar"}}وافق على النشر في طرفية المشغّل خلال دقيقتين.{{else}}Approve deployment in the operator terminal within two minutes.{{end}}</p>{{else if .Busy}}<p role="status">{{.T.Busy}}…</p>
{{else if eq .S.State "ready"}}<p>{{.T.Note}}</p>{{if .Allowed}}<form method="post" action="/deploy?lang={{.Lang}}"><button>{{.T.Start}}</button></form>{{else}}<p>{{.T.Locked}}</p>{{end}}
{{else}}
{{if eq .S.State "failed"}}<p role="alert">{{.T.Failed}} · <bdi>{{.S.Issue}}</bdi></p><p>{{.T.Help}}</p>
{{else if eq .S.State "waiting"}}<p><strong>{{.T.Waiting}}</strong></p><p>{{if eq .Lang "ko"}}첫 파일이 도착하기까지 최대 24시간이 걸릴 수 있습니다. 창을 닫아도 수집기가 실행 중이면 5분마다 확인합니다.{{else if eq .Lang "ar"}}قد يستغرق وصول أول ملف ما يصل إلى 24 ساعة. يتحقق المُجمِّع كل 5 دقائق أثناء تشغيله حتى بعد إغلاق الصفحة.{{else}}The first file can take up to 24 hours to arrive. While running, the collector checks every 5 minutes, even if you close this tab.{{end}}</p>
{{else}}<p><strong>{{.T.Files}} {{.S.Files}}　{{.T.Rows}} {{.S.Rows}}　{{.T.Rev}} {{.S.Revision}}</strong></p><p>{{if eq .Lang "ko"}}이 기기에 저장했습니다. 15분마다 새 파일을 확인합니다. 청구에는 아직 반영되지 않습니다.{{else if eq .Lang "ar"}}حُفظ محليًا. يجري التحقق كل 15 دقيقة. لم يُطبّق على الفوترة.{{else}}Saved locally. Checks every 15 minutes. Not applied to billing.{{end}}</p>{{end}}
{{if .Valid}}{{if .S.Console}}<a href="http://127.0.0.1:5200/?service=api&amp;lang={{.Lang}}#/source-data?view=overview&amp;cost-source=aws&amp;lang={{.Lang}}">{{.F.Explorer}} →</a>{{else if .Viewing}}<a href="/review?lang={{.Lang}}">{{.F.Open}}</a>{{else}}<p>{{.F.Locked}}</p>{{end}}{{end}}
{{if and .Viewing .S.Previous}}<p><a href="/review?period=previous&lang={{.Lang}}">{{.S.Previous}} · {{.F.Explorer}}</a></p>{{end}}
<form method="post" action="/check?lang={{.Lang}}"><button>{{.T.Check}}</button></form>{{if or (eq .S.State "waiting") (eq .S.State "received")}}<p>{{.F.Reason}}</p>{{end}}
{{end}}</section></article></main></html>`))
