import {
  Quote,
  GroupSummary,
  ComparisonView,
  displayAmount,
} from "./ScenarioFields";
import {
  sample,
  blank,
  pack,
  checkedUpload,
  verifyComparison,
} from "./scenario";
import { useEffect, useRef, useState } from "react";
import { text } from "../shared/copy";
import { Button } from "../shared/controls/Button";
import type { Locale } from "../shared/types";
import "./cost-assistant.css";

import {
  checkedAnswer,
  checkedTopics,
  topics,
  type Answer,
  type Evidence,
} from "./cost-assistant";

export function CostAssistant({
  api,
  csrf,
  demo,
  l,
  evidence,
}: {
  api: string;
  csrf: string;
  demo: boolean;
  l: Locale;
  evidence?: Evidence;
}) {
  const t = (en: string, ko: string, ar: string) => text(l, en, ko, ar);
  const upload = !evidence;
  const currency = evidence?.part.unit ?? "USD";
  const [offer, setOffer] = useState(upload ? sample : blank);
  const [compare, setCompare] = useState(upload);
  const file = useRef<HTMLInputElement>(null);
  const [question, ask] = useState("");
  const [answer, show] = useState<Answer>();
  const [state, setState] = useState("idle");
  const pending = useRef<AbortController | null>(null);
  useEffect(() => {
    show(undefined);
    setState("idle");
    ask(upload ? "RI / Savings Plans" : "");
    setOffer(upload ? sample : blank);
    setCompare(upload);
    if (file.current) file.current.value = "";
    return () => pending.current?.abort();
  }, [csrf, evidence, api, upload]);
  const busy = state === "pending";
  async function submit() {
    if (busy || !question.trim()) return;
    pending.current?.abort();
    const ac = new AbortController();
    pending.current = ac;
    setState("pending");
    show(undefined);
    try {
      const input = {
        question: question.trim(),
        ...(compare ? { scenario: offer } : {}),
      };
      const packed = upload ? await pack(file.current!.files![0]) : undefined;
      const r = await fetch(api + (upload ? "/scenario" : "/query"), {
        method: "POST",
        cache: "no-store",
        signal: ac.signal,
        headers: {
          "Content-Type": "application/json",
          "X-HB-Local-Client": "1",
          "X-HB-Client": "console",
          "X-CSRF-Token": csrf,
        },
        body: JSON.stringify(
          evidence
            ? {
                ...evidence.query,
                snapshot: evidence.snapshot,
                assistant: input,
              }
            : { csv: packed?.csv, ...input },
        ),
      });
      if (!r.ok) throw Error();
      const data = await r.json();
      const result = evidence
        ? checkedAnswer(evidence, data)
        : checkedTopics(checkedUpload(data, packed!.snapshot));
      verifyComparison(compare ? offer : undefined, result.scenario);
      if (!ac.signal.aborted) {
        show(result);
        setState("ready");
      }
    } catch {
      if (!ac.signal.aborted) setState("error");
    }
  }
  const money = (value: string) => (
    <bdi dir="ltr">
      {displayAmount(value)} {currency}
    </bdi>
  );
  const title = t("Cost assistant", "비용 분석 도우미", "مساعد تحليل التكاليف");
  const missing = t("Insufficient data", "데이터 부족", "بيانات غير كافية");
  const checks = {
    concentration: t(
      "The leading service accounts for at least half of positive service totals. Check its usage and rates first.",
      "가장 큰 서비스가 양수인 서비스별 순비용 합계의 절반 이상을 차지합니다. 이 서비스의 사용량과 요율부터 확인하세요.",
      "تمثل الخدمة الأعلى تكلفة نصف مجموع تكاليف الخدمات الموجبة على الأقل. راجع استخدامها وأسعارها أولًا.",
    ),
    rates: t(
      "Compare unit prices and quantities for the same service and unit.",
      "같은 서비스와 단위를 기준으로 단가와 사용량을 비교하세요.",
      "قارن أسعار الوحدات والكميات للخدمة والوحدة نفسيهما.",
    ),
    change: t(
      "Daily cost changed. Compare the services billed on the first and last days.",
      "일별 비용이 달라졌습니다. 첫날과 마지막 날에 청구된 서비스를 비교하세요.",
      "تغيرت التكلفة اليومية. قارن الخدمات المفوترة في اليومين الأول والأخير.",
    ),
    history: t(
      "Check the delivery for gaps or credits before forecasting.",
      "예측 전에 수집 기간의 누락과 크레딧을 확인하세요.",
      "تحقق من الفجوات والأرصدة الدائنة قبل التوقع.",
    ),
    baseline: t(
      "Check whether the last week included one-time charges before using this projection.",
      "예상 비용을 사용하기 전에 지난 7일에 일회성 요금이 있었는지 확인하세요.",
      "تحقّق من الرسوم غير المتكررة في الأيام السبعة الماضية قبل استخدام التوقع.",
    ),
    coverage: t(
      "Check which usage is already covered before comparing new commitments.",
      "추가 약정을 비교하기 전에 기존 약정이 적용된 사용량을 확인하세요.",
      "تحقق من الاستخدام المشمول حاليًا قبل مقارنة الالتزامات الجديدة.",
    ),
    utilization: t(
      "Review hourly utilization before reducing capacity.",
      "용량을 줄이기 전에 시간대별 사용률을 검토하세요.",
      "راجع الاستخدام لكل ساعة قبل تقليل السعة.",
    ),
  };
  const sections = {
    cost: (
      <>
        <dt>
          {t(
            "Largest positive service cost",
            "순비용이 가장 큰 서비스",
            "أكبر تكلفة خدمة موجبة",
          )}
        </dt>
        <dd>
          {answer?.top ? (
            <>
              <bdi>
                {answer.top.key[0] || t("Unspecified", "미지정", "غير محدد")}
              </bdi>{" "}
              · {money(answer.top.sum)}
            </>
          ) : (
            t("No positive cost", "양수 비용 없음", "لا توجد تكلفة موجبة")
          )}
        </dd>
        <dt>
          {t(
            "Last day minus first",
            "마지막 날과 첫날의 비용 차이",
            "تكلفة آخر يوم ناقص أول يوم",
          )}
        </dt>
        <dd>{answer?.change != null ? money(answer.change) : missing}</dd>
      </>
    ),
    forecast: (
      <>
        <dt>
          {t("Next 7 days", "향후 7일 예상 비용", "توقع الأيام السبعة التالية")}
        </dt>
        <dd>
          {answer?.nextSeven != null ? money(answer.nextSeven) : missing}
          <p>
            {t(
              "Assumes the last 7 days repeat. Requires full UTC days without gaps or negative daily totals. Net costs may include credits.",
              "직전 7일의 비용이 반복된다고 가정합니다. UTC 기준으로 누락되거나 순비용이 음수인 날이 없어야 합니다. 순비용에는 크레딧이 포함될 수 있습니다.",
              "بافتراض تكرار آخر 7 أيام كاملة بالتوقيت العالمي دون فجوات أو مجاميع يومية سالبة. قد تشمل التكاليف الصافية أرصدة دائنة.",
            )}
          </p>
        </dd>
      </>
    ),
    commitments: answer?.scenario ? (
      <>
        <dt>RI · Savings Plans</dt>
        <dd>
          <ComparisonView t={t} x={answer.scenario} currency={currency} />
        </dd>
      </>
    ) : (
      <>
        <dt>RI · Savings Plans</dt>
        <dd>
          {t(
            "Compare eligible hourly demand with existing coverage. Rates, fees and term are needed to estimate net savings.",
            "시간별 약정 대상 사용량과 기존 약정 적용량을 비교하세요. 순절감액 계산에는 요율, 수수료, 약정 기간이 필요합니다.",
            "قارن الاستخدام المؤهل كل ساعة بالتغطية الحالية. يتطلب تقدير صافي التوفير الأسعار والرسوم ومدة الالتزام.",
          )}
        </dd>
      </>
    ),
    operations: (
      <>
        <dt>{t("Other savings", "약정 외 절감 방법", "طرق أخرى للتوفير")}</dt>
        <dd>
          {t(
            "Check utilization before resizing or scheduling shutdowns. Review storage retention and retrieval charges before changing tiers.",
            "사양 조정이나 예약 중지 전에는 사용률을 확인하세요. 스토리지 등급 변경 전에는 보관 기간과 데이터 조회 요금을 비교하세요.",
            "تحقّق من الاستخدام قبل تغيير الحجم أو جدولة الإيقاف. راجع مدة الاحتفاظ ورسوم الاسترجاع قبل تغيير فئة التخزين.",
          )}
        </dd>
      </>
    ),
  };
  return (
    <section className="fs-assist" aria-label={title}>
      <header className="fs-heading">
        <h3>{title}</h3>
        {upload && <bdi dir="ltr">Hanul Group · 2026 Q3</bdi>}
      </header>
      <p id={upload ? "csv-help" : "cost-help"}>
        {upload
          ? t(
              "Synthetic file only. Analyze sends the CSV to this server without saving. Only categories reach local Qwen.",
              "합성 파일 전용입니다. 분석 시 CSV를 서버에 전송하며 저장하지 않습니다. 로컬 Qwen에는 분류 정보만 전달됩니다.",
              "ملف اصطناعي فقط. يُرسل للتحليل دون حفظ. لا يتلقى Qwen المحلي سوى الفئات.",
            )
          : demo
            ? t(
                "Local Qwen prioritizes topics. Ask about costs, forecasts or savings. Omit sensitive information.",
                "로컬 Qwen이 질문에 맞는 항목을 먼저 보여줍니다. 비용, 예측, 절감 방법을 질문하세요. 민감한 정보는 입력하지 마세요.",
                "يرتب Qwen المحلي المواضيع حسب السؤال. اسأل عن التكلفة أو التوقعات أو التوفير دون معلومات حساسة.",
              )
            : t(
                "Local Qwen receives only the question category and cost signals.",
                "로컬 Qwen에는 질문 유형과 비용 변동 등 범주 정보만 전달합니다.",
                "يتلقى Qwen المحلي فئة السؤال ومؤشرات التكلفة فقط.",
              )}
      </p>
      <form
        autoComplete="off"
        onChange={() => {
          show(undefined);
          setState("idle");
        }}
        onSubmit={(event) => {
          event.preventDefault();
          void submit();
        }}
      >
        {upload && (
          <label className="fs-file">
            {t(
              "Hanul Group CSV · July–September 2026",
              "한울그룹 CSV · 2026년 7~9월",
              "ملف Hanul Group · يوليو–سبتمبر 2026",
            )}
            <input
              ref={file}
              type="file"
              accept=".csv,text/csv"
              required
              disabled={busy}
            />
          </label>
        )}
        <div className="fs-question">
          <label>
            <span>
              {t("Question", "질문", "السؤال")}
              <bdi dir="ltr">{question.length}/300</bdi>
            </span>
            <input
              dir="auto"
              required
              pattern=".*\S.*"
              aria-label={t("Question", "질문", "السؤال")}
              aria-describedby={upload ? "csv-help" : "cost-help"}
              placeholder={t(
                "What could next week cost?",
                "다음 주 예상 비용은?",
                "ما التكلفة المتوقعة للأسبوع المقبل؟",
              )}
              maxLength={300}
              value={question}
              readOnly={busy}
              onChange={(event) => {
                ask(event.target.value);
                show(undefined);
                setState("idle");
              }}
            />
          </label>
          <Button type="submit" busy={busy} variant="primary">
            {busy
              ? t("Analyzing…", "분석 중…", "جارٍ التحليل…")
              : state === "error"
                ? t("Retry", "다시 시도", "إعادة المحاولة")
                : t("Analyze", "분석", "تحليل")}
          </Button>
        </div>
        {!upload && evidence.query.connections[0].split("--")[0] === "aws" && (
          <label className="fs-compare">
            <input
              type="checkbox"
              disabled={busy}
              checked={compare}
              onChange={(e) => setCompare(e.target.checked)}
            />
            {t(
              "Compare RI and Savings Plans",
              "RI 및 Savings Plans 비교",
              "مقارنة RI وSavings Plans",
            )}
          </label>
        )}
        {compare && (
          <Quote
            t={t}
            offer={offer}
            edit={setOffer}
            upload={upload}
            currency={currency}
            busy={busy}
          />
        )}
      </form>
      {state === "error" && (
        <p role="alert">
          {upload
            ? t(
                "Check the three-month CSV, rates and connection, then retry.",
                "3개월치 CSV 형식과 요율, 연결을 확인하고 다시 시도하세요.",
                "تحقق من ملف الأشهر الثلاثة والأسعار والاتصال ثم أعد المحاولة.",
              )
            : t(
                "Analysis unavailable. Refresh the source and retry.",
                "분석할 수 없습니다. 원본을 새로 고친 후 다시 시도하세요.",
                "التحليل غير متاح. حدّث المصدر وأعد المحاولة.",
              )}
        </p>
      )}
      <div role="status" aria-live="polite">
        {answer && (
          <>
            <div className="fs-insight">
              <p>
                {answer.focus
                  ? t(
                      "Topic order by Qwen and rules",
                      "Qwen과 규칙에 따른 표시 순서",
                      "ترتيب المواضيع حسب Qwen والقواعد",
                    )
                  : t(
                      "Qwen unavailable. Showing calculated results.",
                      "Qwen을 사용할 수 없어 계산 결과만 표시합니다.",
                      "Qwen غير متاح. تُعرض النتائج المحسوبة.",
                    )}
              </p>
              {answer.check && (
                <p>
                  <strong>
                    {t("Qwen suggests", "Qwen 추천", "اقتراح Qwen")}
                  </strong>{" "}
                  · {checks[answer.check]}
                </p>
              )}
            </div>
            {answer.summary && <GroupSummary s={answer.summary} t={t} />}
            <dl>
              {[...new Set([answer.focus, ...topics])].map(
                (k) =>
                  k && (
                    <div key={k} className={`fs-topic fs-${k}`}>
                      {sections[k]}
                    </div>
                  ),
              )}
            </dl>
            {evidence && (
              <p>
                {t(
                  "Charge start · UTC · revision",
                  "비용 발생 시작 시각 · UTC · 수집본 버전",
                  "بداية الرسوم · UTC · الإصدار",
                )}{" "}
                {evidence.query.revision} ·{" "}
                <bdi dir="ltr">
                  {evidence.query.time.from} – {evidence.query.time.until}
                </bdi>
              </p>
            )}
          </>
        )}
      </div>
    </section>
  );
}
