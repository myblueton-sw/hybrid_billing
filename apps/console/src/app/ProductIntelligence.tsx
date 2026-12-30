import { useEffect, useRef, useState } from "react";
import type { Locale } from "../shared/types";
import { text } from "../shared/copy";
import { Button } from "../shared/controls/Button";
import { pack } from "./scenario";
import { productSample } from "./product-sample";
import { checkedReport, type Report } from "./product-analysis";
import { ProductDashboard } from "./ProductDashboard";
import "./products.css";

type Props = { api: string; csrf: string; l: Locale };
export type Translate = (en: string, ko: string, ar: string) => string;
export function ProductIntelligence({ api, csrf, l }: Props) {
  const t: Translate = (en, ko, ar) => text(l, en, ko, ar);
  const [report, set] = useState<Report>();
  const [question, ask] = useState("");
  const [submitted, record] = useState("");
  const [status, update] = useState("idle");
  const pending = useRef<AbortController | null>(null);
  const file = useRef<HTMLInputElement>(null);
  const busy = status === "pending";
  function reset() {
    pending.current?.abort();
    set(undefined);
    update("idle");
    record("");
  }
  useEffect(() => {
    reset();
    ask("");
    if (file.current) file.current.value = "";
    return () => pending.current?.abort();
  }, [api, csrf, l]);
  function download() {
    const url = URL.createObjectURL(
      new Blob([productSample()], { type: "text/csv" }),
    );
    const link = document.createElement("a");
    link.href = url;
    link.download = "Hanul-6-clouds-2026-Q3.csv";
    link.click();
    setTimeout(() => URL.revokeObjectURL(url), 1000);
  }
  async function analyze() {
    const source = file.current?.files?.[0];
    if (!source || busy) return;
    const prompt =
      question.trim() ||
      t(
        "Where can we save?",
        "어떤 제품의 비용을 가장 많이 절감할 수 있나요?",
        "أين يمكننا خفض التكلفة؟",
      );
    pending.current?.abort();
    const controller = new AbortController();
    pending.current = controller;
    update("pending");
    try {
      const { csv, snapshot } = await pack(source);
      if (controller.signal.aborted) return;
      const response = await fetch(api + "/scenario", {
        method: "POST",
        cache: "no-store",
        signal: controller.signal,
        headers: {
          "Content-Type": "application/json",
          "X-HB-Local-Client": "1",
          "X-HB-Client": "console",
          "X-CSRF-Token": csrf,
        },
        body: JSON.stringify({ version: "product-v1", csv, question: prompt }),
      });
      if (!response.ok) throw Error();
      const result = checkedReport(await response.json(), snapshot);
      if (!controller.signal.aborted) {
        set(result);
        record(prompt);
        update("ready");
      }
    } catch {
      if (!controller.signal.aborted) {
        set(undefined);
        update("error");
      }
    }
  }
  return (
    <section className="pc" aria-busy={busy}>
      <div className="pc-title">
        <div>
          <h3>
            {t(
              "Product cost analysis",
              "제품별 비용 분석",
              "تحليل تكلفة المنتجات",
            )}
          </h3>
          <p>
            {t(
              "Synthetic group data",
              "가상 그룹 데이터",
              "بيانات مجموعة افتراضية",
            )}{" "}
            · 2026 Q3 · USD
          </p>
        </div>
        <button className="pc-link" onClick={download} type="button">
          {t("Download sample CSV", "예제 CSV 다운로드", "تنزيل نموذج CSV")}
        </button>
      </div>
      <form
        onSubmit={(e) => {
          e.preventDefault();
          void analyze();
        }}
      >
        <div className="pc-inputs">
          <label className="pc-file">
            <span>{t("Choose CSV", "CSV 선택", "اختر CSV")}</span>
            <input
              ref={file}
              type="file"
              accept=".csv"
              required
              disabled={busy}
              onChange={reset}
            />
          </label>
          <label className="pc-ask">
            <b dir="ltr">Qwen</b>
            <input
              aria-label={t("Question", "질문", "السؤال")}
              dir="auto"
              value={question}
              maxLength={300}
              readOnly={busy}
              placeholder={t(
                "Where can we save?",
                "어떤 제품의 비용을 가장 많이 절감할 수 있나요?",
                "أين يمكننا خفض التكلفة؟",
              )}
              onChange={(e) => ask(e.target.value)}
            />
          </label>
          <Button variant="primary" type="submit" busy={busy}>
            {busy
              ? t("Analyzing…", "분석 중…", "جارٍ التحليل…")
              : t("Analyze", "분석하기", "تحليل")}
          </Button>
        </div>
        {!report && (
          <p>
            {t(
              "Use the sample layout for 92 UTC days. Only upload synthetic data. The local model receives categories, never CSV rows.",
              "92일치 UTC 기준 예제 형식의 가상 데이터만 올리세요. 로컬 모델에는 질문 유형과 비용 신호만 전달합니다.",
              "استخدم نموذج 92 يومًا بتوقيت UTC وبيانات افتراضية فقط. يتلقى النموذج المحلي فئات السؤال ومؤشرات التكلفة فقط.",
            )}
          </p>
        )}
        {status === "error" && (
          <p role="alert">
            {t(
              "Analysis failed. Check the connection, dates, duplicate rows and unit prices, then retry.",
              "분석하지 못했습니다. 연결 상태, 날짜, 중복 행과 단가를 확인하고 다시 시도하세요.",
              "تعذّر التحليل. تحقق من الاتصال والتواريخ والصفوف المكررة والأسعار ثم أعد المحاولة.",
            )}
          </p>
        )}
      </form>
      {report && (
        <ProductDashboard
          key={report.snapshot}
          report={report}
          t={t}
          prompt={submitted}
        />
      )}
    </section>
  );
}
