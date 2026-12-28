package main

import "html/template"

type flowText struct{ Explorer, Pending, Held, Billing, Reason, Open, Prompt, Confirm, Denied, Back, Service, Total, Empty, Locked string }

var flow = map[string]flowText{
	"ko": {"비용 탐색기", "검증 대기", "내부 정산", "청구서 발행 없음", "비용 탐색기에서 월별 원가와 AWS 청구서 금액을 비교하고 계약별로 배분할 수 있습니다. 고객에게 청구서를 발행하지 않습니다.", "비용 조회 및 월 정산", "60초 안에 조회를 요청하고 수집기 터미널에 같은 코드가 표시되면 입력하세요. 이번 조회에만 사용됩니다.", "조회 승인 요청", "조회 요청이 만료되었거나 승인되지 않았습니다. 수집 상태를 확인한 후 다시 시도하세요.", "수집 상태로 돌아가기", "서비스", "통화별 합계", "수집한 파일에 비용 행이 없습니다.", "비용을 보려면 수집기를 --view-costs 옵션으로 실행하세요."},
	"en": {"Cost explorer", "Pending verification", "Internal settlement", "Not billed", "After collection, compare costs with the AWS invoice and allocate them across contracts.", "View live costs", "Click below. If the collector terminal shows the same code, enter it there within 60 seconds for this view only.", "Request access", "Request expired or not approved. Check collection status and try again.", "Back to collection", "Service", "Currency total", "No cost rows in the files.", "Run the collector with --view-costs to view costs."},
	"ar": {"مستكشف التكاليف", "بانتظار التحقق", "التسوية الداخلية", "لم تُدرج في الفاتورة", "بعد الجمع قارن التكاليف بفاتورة AWS ووزّعها على العقود.", "عرض التكاليف الفعلية", "اضغط أدناه. إذا ظهر الرمز نفسه في طرفية المجمّع فأدخله هناك خلال 60 ثانية لهذا العرض فقط.", "طلب الموافقة", "انتهت صلاحية الطلب أو لم تتم الموافقة عليه. تحقق من حالة الجمع ثم أعد المحاولة.", "العودة إلى الجمع", "الخدمة", "الإجمالي حسب العملة", "لا توجد صفوف تكلفة في الملفات.", "شغّل المجمّع مع ‎--view-costs لعرض التكاليف."},
}

var costPage = template.Must(template.New("cost").Funcs(template.FuncMap{"money": displayAmount}).Parse(head + `<h1>{{.F.Explorer}}</h1>
{{if .Code}}<section><h2><bdi>{{.Code}}</bdi></h2><p>{{.F.Prompt}}</p><form autocomplete="off" action="/costs?lang={{.Lang}}" method="post"><input type="hidden" name="code" value="{{.Code}}">` + checkpointControl + entry + `<button>{{.F.Confirm}}</button></form></section>
{{else if .Period}}<h2><bdi>{{.Period}}</bdi> · {{.T.Rev}} {{.Rev}}</h2>` + checkpointView + `<article class="result"><section>
{{if .Rows}}<table><thead><tr><th>{{.F.Service}}</th><th>{{if eq .Lang "ko"}}청구 원가{{else if eq .Lang "ar"}}التكلفة المفوترة{{else}}Billed cost{{end}}</th></tr></thead><tbody>{{range .Rows}}<tr>{{if .Total}}<th scope="row">{{$.F.Total}}</th>{{else}}<td><bdi>{{.Service}}</bdi></td>{{end}}<td><bdi dir="ltr">{{if eq .Currency "USD"}}{{money .Amount}}{{else}}{{.Amount}}{{end}} {{.Currency}}</bdi></td></tr>{{end}}</tbody></table>{{else}}<p>{{.F.Empty}}</p>{{end}}</section><section>` + monthly + `</section></article>
{{else}}<p role="alert">{{.F.Denied}}</p>{{end}}
<p><a href="/?lang={{.Lang}}">{{.F.Back}}</a></p></main></html>`))
