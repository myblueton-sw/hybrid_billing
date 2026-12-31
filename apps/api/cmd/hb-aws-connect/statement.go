package main

type ledgerText struct {
	Title, Current, Closed, Intro, Invoice, Amount, Contracts, Help, Pending, Match, Different, Invalid, Unsupported, Bad, Unassigned, Delta, Weight, Charge, Residual, Rounding, Notice string
}

var ledgerCopy = map[string]ledgerText{
	"ko": {"월 정산 · 내부 청구 내역", "당월 잠정", "기간 종료", "선택 사항입니다. 이 계정과 해당 월의 AWS 청구서 금액을 입력하면 원가와 비교합니다.", "AWS 청구서 번호", "청구서 금액 (USD)", "고객별 계약 배분", "한 줄에 고객 ID, 계약 ID, 배분 가중치를 공백으로 구분하세요. 첫 계약에 남은 센트를 배분합니다.", "청구서 미확인", "입력액 일치", "입력액 불일치", "청구서 번호와 금액을 확인하세요.", "USD 단일 통화만 배분할 수 있습니다.", "고객과 계약 조합은 중복 없이 입력하고 가중치는 양의 정수를 사용하세요.", "배분 전 · 계약을 입력하면 내부 청구 내역을 계산합니다.", "원가 − 청구서", "가중치", "내부 청구액", "잔여 배분", "원가 − 반올림 합계", "내부 계산용입니다. 수동 배분은 미리보기이며 청구서를 발행하지 않습니다."},
	"en": {"Monthly settlement · Internal charges", "Provisional", "Period ended", "Optional. Compare the AWS invoice for this account and month with the source total.", "AWS invoice ID", "Invoice amount (USD)", "Contract allocation", "One customer ID, contract ID and integer weight per line, separated by spaces. The first contract gets residual cents.", "Invoice unverified", "Entered amount matches", "Entered amount differs", "Check invoice ID and amount.", "Allocation requires a single USD total.", "Use unique customer and contract pairs and positive integer weights.", "Enter contracts to calculate internal charges.", "Cost − invoice", "Weight", "Internal charge", "Residual", "Cost − rounded total", "Internal calculation only. Manual allocation is a preview. No invoices are issued."},
	"ar": {"التسوية الشهرية والتكاليف الداخلية", "مؤقت", "انتهت الفترة", "اختياري. قارن فاتورة AWS لهذا الحساب والشهر بالتكلفة.", "رقم فاتورة AWS", "مبلغ الفاتورة (USD)", "توزيع العقود", "في كل سطر أدخل معرّف العميل ومعرّف العقد والوزن مفصولة بمسافات. يتلقى العقد الأول السنتات المتبقية.", "الفاتورة غير مؤكدة", "المبلغ المدخل مطابق", "المبلغ المدخل مختلف", "تحقق من رقم الفاتورة والمبلغ.", "يتطلب التوزيع إجماليًا واحدًا بالدولار.", "استخدم أزواجًا فريدة وأوزانًا صحيحة موجبة.", "أدخل العقود لحساب التكاليف الداخلية.", "التكلفة − الفاتورة", "الوزن", "التكلفة الداخلية", "المتبقي", "التكلفة − الإجمالي المقرّب", "حساب داخلي فقط. التوزيع اليدوي للمعاينة فقط. لا تصدر فواتير."},
}

const entry = `<details><summary>{{.L.Title}} · <bdi>{{.Month}}</bdi></summary><p>{{.L.Intro}}</p>
<label>{{.L.Invoice}}<input dir="ltr" name="invoice" maxlength="60"></label>
<label>{{.L.Amount}}<input dir="ltr" name="amount" maxlength="48" inputmode="decimal"></label>
<label>{{.L.Contracts}}<textarea dir="ltr" rows="3" name="contracts" maxlength="3200" placeholder="customer-A contract-01 60&#10;customer-B contract-02 40"></textarea></label>
<p>{{.L.Help}}</p></details>`

const monthly = `<h2>{{.L.Title}}</h2><p class="hold">{{if .Closed}}{{.L.Closed}}{{else}}{{.L.Current}}{{end}} · {{.L.Notice}}</p>
{{with .Ledger}}<strong {{if or (eq .Status $.L.Different) (eq .Status $.L.Invalid)}}class="different"{{end}}>{{.Status}}</strong>
{{if .Ref}}<p><bdi>{{.Ref}} · {{money .Invoice}} USD</bdi></p><p>{{$.L.Delta}}　<bdi dir="ltr">{{money .Difference}} USD</bdi></p>{{end}}
{{if .Error}}<p role="status">{{.Error}}</p>{{else}}
<table><thead><tr><th>{{$.L.Contracts}}</th><th>{{$.L.Weight}}</th><th>{{$.L.Charge}}</th></tr></thead><tbody>
{{range .Lines}}<tr><td><bdi>{{.ID}}</bdi></td><td>{{.Weight}}</td><td><bdi dir="ltr">{{money .Amount}} USD</bdi></td></tr>{{end}}
<tr><th colspan="2">{{$.F.Total}}</th><td><bdi dir="ltr">{{money .Total}} USD</bdi></td></tr></tbody></table>
<small>{{$.L.Residual}} · <bdi dir="ltr">{{.Residual}} · {{money .Leftover}} USD</bdi><br>{{$.L.Rounding}} · <bdi dir="ltr">{{money .Rounding}} USD</bdi></small>{{end}}{{end}}`
