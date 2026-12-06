import { useMemo } from "react";
import type { Locale } from "../../../../../shared/types";
import { text as t } from "../../../../../shared/copy";
import { useAdminClient } from "../../../../../service/context";
import { fxReads, type Snapshot } from "../../../../pricing/pages/fx-records/api";
import { appliedEntry, problemOf, rateText } from "../../../../pricing/pages/fx-records/model";
import { useDetail, type Loaded } from "../../../../pricing/pages/fx-records/parts";
import type { ChargeLine, ContextHeader, FXHeader } from "./contract";
import { Identifier } from "./Fields";

export const x = {
  title: (l: Locale) => t(l, "Currency conversion", "통화 환산", "تحويل العملة"),
  lead: (l: Locale, from: string, to: string) => t(l, `The charge was rated in ${from} and converted to ${to} with the rate snapshot below. Line amounts include the conversion fee.`, `청구 금액은 ${from}로 계산된 뒤 아래 환율 스냅샷으로 ${to}로 환산되었습니다. 행 금액에는 환산 수수료가 포함됩니다.`, `احتُسبت الرسوم بعملة ${from} ثم حُوّلت إلى ${to} بلقطة الأسعار أدناه. تشمل مبالغ البنود رسوم التحويل.`),
  use: (l: Locale, u: string) => u === "correction" ? t(l, "Correction at the recorded rate", "기록된 환율로 정정", "تصحيح بالسعر المسجّل") : t(l, "Billing", "청구", "الفوترة"),
  source: (l: Locale) => t(l, "Rated total (before conversion)", "환산 전 계산 합계", "الإجمالي المحتسب (قبل التحويل)"),
  amounts: (l: Locale) => t(l, "Converted amounts, sum of lines", "환산 금액(행 합계)", "المبالغ المحوّلة، مجموع البنود"),
  fees: (l: Locale) => t(l, "Conversion fees, sum of lines", "환산 수수료(행 합계)", "رسوم التحويل، مجموع البنود"),
  total: (l: Locale) => t(l, "Billed total", "청구 합계", "الإجمالي المفوتر"),
  amountDiff: (l: Locale) => t(l, "Line rounding difference, converted amounts", "행 반올림 차이(환산 금액)", "فرق تقريب البنود، المبالغ المحوّلة"),
  feeDiff: (l: Locale) => t(l, "Line rounding difference, fees", "행 반올림 차이(수수료)", "فرق تقريب البنود، الرسوم"),
  noAction: (l: Locale) => t(l, "No action is needed.", "조치할 필요가 없습니다.", "لا يلزم أي إجراء."),
  lineAmount: (l: Locale) => t(l, "Line amount", "행 금액", "مبلغ البند"),
  diffHelp: (l: Locale) => t(l, "A line rounding difference is the sum of rounded lines minus the total converted once. It is already inside the billed total and is not a separate line.", "행 반올림 차이는 행별로 반올림한 합계에서 합계를 한 번에 환산한 값을 뺀 것입니다. 이미 청구 합계에 들어 있으며 별도 행이 아닙니다.", "فرق تقريب البنود هو مجموع البنود المقرّبة ناقص الإجمالي المحوّل مرة واحدة. وهو مُدرج في الإجمالي المفوتر وليس بندًا منفصلًا."),
  snapshot: (l: Locale) => t(l, "Rate snapshot", "환율 스냅샷", "لقطة الأسعار"),
  purpose: (l: Locale) => t(l, "Use", "용도", "الاستخدام"),
  applied: (l: Locale) => t(l, "Applied rate", "적용 환율", "السعر المطبّق"),
  quoted: (l: Locale) => t(l, "Quoted rate", "고시 환율", "السعر المعلن"),
  sales: (l: Locale) => t(l, "Sales rate (with spread)", "판매 환율(스프레드 포함)", "سعر البيع (مع الهامش)"),
  dateUsed: (l: Locale) => t(l, "Rate date used", "적용 기준일", "تاريخ السعر المستخدم"),
  policy: (l: Locale) => t(l, "Policy and version", "정책·버전", "السياسة والإصدار"),
  mode: (l: Locale) => t(l, "Amount rounding", "금액 반올림", "تقريب المبلغ"),
  loading: (l: Locale) => t(l, "Reading the applied rate…", "적용 환율을 조회하는 중…", "جارٍ قراءة السعر المطبّق…"),
  denied: (l: Locale) => t(l, "The applied rate is shown to installation administrators. Ask one to open this snapshot in Exchange rates and rounding, FX records.", "적용 환율은 설치 관리자에게만 표시됩니다. 설치 관리자에게 환율·반올림 정책의 환율 운영 기록에서 이 스냅샷을 열어 달라고 요청하세요.", "يظهر السعر المطبّق لمسؤولي التثبيت. اطلب من أحدهم فتح هذه اللقطة في أسعار الصرف والتقريب، سجلات الصرف."),
  failed: (l: Locale) => t(l, "The applied rate could not be read. The amounts above are still the recorded amounts. Reload the context to try again.", "적용 환율을 조회하지 못했습니다. 위 금액은 그대로 기록된 금액입니다. 맥락을 다시 불러와 재시도하세요.", "تعذّرت قراءة السعر المطبّق. المبالغ أعلاه هي المبالغ المسجّلة. أعد تحميل السياق للمحاولة مجددًا."),
  several: (l: Locale, n: number) => t(l, `This snapshot holds ${n} billing rates for this customer and currency pair, and the document does not name which one applied. Compare them before confirming: open the snapshot in FX records.`, `이 스냅샷에는 이 고객·통화쌍의 청구 환율이 ${n}개 있으며 문서에는 어느 것을 적용했는지 나와 있지 않습니다. 확인하기 전에 비교하세요. 환율 운영 기록에서 스냅샷을 여세요.`, `تحتوي هذه اللقطة على ${n} أسعار فوترة لهذا العميل وزوج العملات، ولا يحدد المستند أيها طُبّق. قارن بينها قبل التأكيد: افتح اللقطة في سجلات الصرف.`),
  none: (l: Locale) => t(l, "This snapshot no longer lists a billing rate for this customer and currency pair. Do not confirm the document; open the snapshot in FX records.", "이 스냅샷에 이 고객·통화쌍의 청구 환율이 더 이상 없습니다. 문서를 확인하지 말고 환율 운영 기록에서 스냅샷을 여세요.", "لم تعد هذه اللقطة تتضمن سعر فوترة لهذا العميل وزوج العملات. لا تؤكد المستند؛ افتح اللقطة في سجلات الصرف."),
  sourceAmount: (l: Locale) => t(l, "Rated amount", "환산 전 금액", "المبلغ المحتسب"),
  converted: (l: Locale) => t(l, "Converted", "환산 금액", "المبلغ المحوّل"),
  fee: (l: Locale) => t(l, "Fee", "수수료", "الرسوم"),
};

const pair = (c: string, a: string) => `${c} ${a}`;

function RateFacts({ rows }: { rows: [string, string][] }) {
  return <dl className="b09-doc-facts">{rows.map(([k, v]) => <div key={k}><dt>{k}</dt><dd><Identifier>{v}</Identifier></dd></div>)}</dl>;
}

export function AppliedRate({ l, header, fx, state }: { l: Locale; header: ContextHeader; fx: FXHeader; state: Loaded<Snapshot> }) {
  const r = fx.rate, from = fx.source_currency, to = header.currency;
  if (r) {
    return <RateFacts rows={[[x.sales(l), rateText(r.unit, from, r.sales_rate, to)], [x.quoted(l), rateText(r.unit, from, r.quoted_rate, to)], [x.dateUsed(l), r.date_used || r.month || r.date],
      [x.policy(l), `${r.policy} v${r.version}`], [x.mode(l), r.quantum ? `${r.amount_mode} / ${r.quantum}` : r.amount_mode]]} />;
  }
  if (state.status === "idle" || state.status === "loading") return <p role="status">{x.loading(l)}</p>;
  if (state.status === "error") return <p>{problemOf(state.error) === "denied" ? x.denied(l) : x.failed(l)}</p>;
  const found = appliedEntry(state.value, fx.source_currency, header.currency, header.customer);
  if (found.state === "several") return <p role="status">{x.several(l, found.count)}</p>;
  if (found.state === "none") return <p role="alert">{x.none(l)}</p>;
  const e = found.entry;
  return <RateFacts rows={[[x.sales(l), rateText(e.unit, e.need.source, e.salesRate, e.need.target)], [x.quoted(l), rateText(e.unit, e.need.source, e.quotedRate, e.need.target)],
    [x.dateUsed(l), e.dateUsed], [x.policy(l), `${e.policy} v${e.version}`], [x.mode(l), e.quantum ? `${e.amountMode} / ${e.quantum}` : e.amountMode]]} />;
}

export function ConversionFacts({ l, header, fx, applied }: { l: Locale; header: ContextHeader; fx: FXHeader; applied: Loaded<Snapshot> }) {
  const to = header.currency, from = fx.source_currency;
  const calc: [string, string, string, boolean][] = [
    ["", x.source(l), pair(from, fx.source_total), false], ["→", x.amounts(l), pair(to, fx.amounts), false],
    ["+", x.fees(l), pair(to, fx.fees), false], ["=", x.total(l), pair(to, fx.total), true],
  ];
  return (
    <section className="b09-doc-fx" aria-labelledby="b09-doc-fx-title">
      <h5 id="b09-doc-fx-title">{x.title(l)}</h5>
      <p>{x.lead(l, from, to)}</p>
      <dl className="b09-doc-calc">{calc.map(([op, k, v, total]) => (
        <div key={k} className={total ? "b09-doc-calc-total" : undefined}>
          <dt><span aria-hidden="true" className="b09-doc-op">{op}</span>{k}</dt>
          <dd>{total ? <strong><Identifier>{v}</Identifier></strong> : <Identifier>{v}</Identifier>}</dd>
        </div>
      ))}</dl>
      <div className="b09-doc-fx-run">
        <dl className="b09-doc-facts">
          <div><dt>{x.amountDiff(l)}</dt><dd><Identifier>{pair(to, fx.amount_difference)}</Identifier></dd></div>
          <div><dt>{x.feeDiff(l)}</dt><dd><Identifier>{pair(to, fx.fee_difference)}</Identifier></dd></div>
        </dl>
        <p>{x.diffHelp(l)} {x.noAction(l)}</p>
      </div>
      <div className="b09-doc-fx-run">
        <dl className="b09-doc-facts">
          <div><dt>{x.snapshot(l)}</dt><dd><Identifier>{fx.snapshot}</Identifier></dd></div>
          <div><dt>{x.purpose(l)}</dt><dd>{x.use(l, fx.use)}</dd></div>
        </dl>
      </div>
      <h5>{x.applied(l)}</h5>
      <AppliedRate l={l} header={header} fx={fx} state={applied} />
    </section>
  );
}

export function ConvertedLine({ l, header, line }: { l: Locale; header: ContextHeader; line: ChargeLine }) {
  if (!header.fx || line.source_amount === undefined) return null;
  return (
    <p>
      {x.sourceAmount(l)}: <Identifier>{pair(header.fx.source_currency, line.source_amount)}</Identifier>
      {" · "}{x.converted(l)} <Identifier>{pair(header.currency, line.converted_amount ?? "")}</Identifier>
      {" + "}{x.fee(l)} <Identifier>{pair(header.currency, line.fee ?? "")}</Identifier>
      {" = "}{x.lineAmount(l)} <Identifier>{pair(header.currency, line.amount)}</Identifier>
    </p>
  );
}

export default function FXFacts({ l, header }: { l: Locale; header: ContextHeader }) {
  const api = useAdminClient();
  const reads = useMemo(() => fxReads(api), [api]);
  const fx = header.fx;
  const [applied] = useDetail<Snapshot>(fx && !fx.rate ? fx.snapshot : null, () => reads.snapshot(fx!.snapshot));
  return fx ? <ConversionFacts l={l} header={header} fx={fx} applied={applied} /> : null;
}
