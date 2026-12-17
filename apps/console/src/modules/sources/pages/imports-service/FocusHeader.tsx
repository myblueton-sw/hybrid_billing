import { useState } from "react";
import type { Locale } from "../../../../shared/types";
import { text } from "../../../../shared/copy";
import { Button } from "../../../../shared/controls/Button";
import { compareHeader, datasets, digest, type Dataset, type Conditions } from "./focus-header";
import { conditionLabel } from "./focus-conditions";
import notice from "../../../../../../../packages/contracts/focus/NOTICE.md?raw";
import "./focus-header.css";

export function FocusHeader({ l }: { l: Locale }) {
  const [dataset, setDataset] = useState(datasets[0]);
  const t = (en: string, ko: string, ar: string) => text(l, en, ko, ar);
  return (
    <section className="focus-header" aria-labelledby="focus-title">
      <h3 id="focus-title">{t("Compare FOCUS 1.5 columns", "FOCUS 1.5 열 비교", "مقارنة أعمدة FOCUS 1.5")}</h3>
      <p>
        {t(
          "Compare header names on this device. This does not import rows, verify provider support or authorize billing.",
          "이 기기에서 열 이름만 비교합니다. 데이터를 수집하거나 공급자 지원 여부를 검증하지 않으며 청구도 승인하지 않습니다.",
          "قارن أسماء الأعمدة على هذا الجهاز فقط. لا تستورد المقارنة الصفوف ولا تتحقق من دعم المزوّد ولا تسمح بالفوترة.",
        )}
      </p>
      <label>
        {t("Dataset", "데이터셋", "مجموعة البيانات")}{" "}
        <select dir="ltr" value={dataset.id} onChange={(e) => setDataset(datasets.find((d) => d.id === e.target.value)!)}>
          {datasets.map((d) => (
            <option key={d.id}>{d.id}</option>
          ))}
        </select>
      </label>
      {dataset.preview && <strong>{t("Preview", "미리 보기 규격", "معاينة")}</strong>}
      {dataset.requires && (
        <p>
          {t("Required for", "필수 적용 조건", "مطلوب عند")} {conditionLabel(l, dataset.requires)}
        </p>
      )}
      <Comparison key={dataset.id} l={l} dataset={dataset} />
      <details>
        <summary>{t("Contract and license", "열 정의 및 라이선스", "التعريف والترخيص")}</summary>
        <p dir="ltr">
          FOCUS 1.5 · SHA-256 <code>{digest}</code>
        </p>
        <pre lang="en" dir="ltr">
          {notice}
        </pre>
      </details>
    </section>
  );
}

function Comparison({ l, dataset }: { l: Locale; dataset: Dataset }) {
  const [header, setHeader] = useState("");
  const [flags, setFlags] = useState<Conditions>({});
  const [result, setResult] = useState<ReturnType<typeof compareHeader>>();
  const t = (en: string, ko: string, ar: string) => text(l, en, ko, ar);
  const keys = [...new Set(dataset.columns.filter((c) => c.level === "Conditional").flatMap((c) => c.when))];
  const group = (title: string, columns: Dataset["columns"]) => (
    <div>
      <h4>
        {title} · {columns.length}
      </h4>
      {columns.map((c) => (
        <div key={c.id} className="focus-field">
          <bdi dir="ltr">{c.id}</bdi>
          <span>{c.when.map((k) => conditionLabel(l, k)).join(t(" and ", " 및 ", " و"))}</span>
        </div>
      ))}
    </div>
  );
  return (
    <div className="focus-compare">
      <div>
        <label>
          {t(
            "Column names only, separated by commas or tabs",
            "열 이름만 쉼표 또는 탭으로 구분해 입력하세요",
            "أسماء الأعمدة فقط، مفصولة بفواصل أو علامات جدولة",
          )}
          <textarea
            dir="ltr"
            value={header}
            rows={6}
            maxLength={16385}
            spellCheck={false}
            autoComplete="off"
            placeholder="BillingAccountId,BilledCost"
            onChange={(e) => {
              setHeader(e.target.value);
              setResult(undefined);
            }}
          />
        </label>
        {keys.length > 0 && (
          <details>
            <summary>
              {t("Operating conditions", "적용 조건", "شروط التشغيل")} ·{" "}
              <bdi dir="ltr">
                {Object.keys(flags).length} / {keys.length}
              </bdi>
            </summary>
            <div className="focus-grid">
              {keys.map((k) => (
                <fieldset key={k}>
                  <legend>{conditionLabel(l, k)}</legend>
                  {[true, false, undefined].map((v) => (
                    <label key={String(v)}>
                      <input
                        type="radio"
                        name={"focus-" + k}
                        checked={flags[k] === v}
                        onChange={() => {
                          const next = { ...flags };
                          if (v === undefined) delete next[k];
                          else next[k] = v;
                          setFlags(next);
                          setResult(undefined);
                        }}
                      />
                      {v === undefined ? t("Unknown", "미확인", "غير معروف") : v ? t("Yes", "예", "نعم") : t("No", "아니요", "لا")}
                    </label>
                  ))}
                </fieldset>
              ))}
            </div>
          </details>
        )}
        <div className="focus-actions">
          <Button variant="primary" onClick={() => setResult(compareHeader(dataset, header, flags))}>
            {t("Compare columns", "열 비교", "مقارنة الأعمدة")}
          </Button>
          <Button
            onClick={() => {
              setHeader("");
              setFlags({});
              setResult(undefined);
            }}
          >
            {t("Reset", "초기화", "إعادة ضبط")}
          </Button>
        </div>
      </div>
      <div aria-live="polite">
        {result === undefined ? (
          <p>
            {t(
              "No comparison yet. Unconfirmed conditions stay unresolved.",
              "아직 비교하지 않았습니다. 확인하지 않은 조건은 미확인으로 표시합니다.",
              "لم تبدأ المقارنة. تظل الشروط غير المؤكدة دون حسم.",
            )}
          </p>
        ) : !result ? (
          <p>
            {t(
              "Enter one line with 1–256 column names without blank fields or surrounding spaces.",
              "빈 항목이나 앞뒤 공백 없이 열 이름 1~256개를 한 줄로 입력하세요.",
              "أدخل في سطر واحد من اسم واحد إلى 256 اسماً دون حقول فارغة أو مسافات طرفية.",
            )}
          </p>
        ) : (
          <>
            <p>
              {t("Recognized", "확인된 표준 열", "أعمدة معروفة")} {result.observed} · {t("Unsupported", "미지원", "غير مدعومة")}{" "}
              {result.unsupported} · {t("Duplicates", "중복", "مكررة")} {result.duplicates} · {t("Extensions", "확장 열", "إضافات")}{" "}
              {result.extensions}
            </p>
            {group(t("Missing mandatory columns", "누락된 필수 열", "الأعمدة الإلزامية المفقودة"), result.mandatory)}
            {group(
              t("Missing under confirmed conditions", "확인된 조건에서 누락된 열", "أعمدة مفقودة وفق الشروط المؤكدة"),
              result.required,
            )}
            {group(t("Check applicability", "적용 여부 확인 필요", "تحقق من انطباق الشروط"), result.unresolved)}
          </>
        )}
      </div>
    </div>
  );
}
