import { useState } from "react";
import type { Locale } from "../../../../shared/types";
import { Button } from "../../../../shared/controls/Button";
import { currencyDigits } from "../../../calculation/pages/billing-runs/runs-model";
import { Amount } from "../../../calculation/pages/billing-runs/RunParts";
import { translator } from "./adjustments-copy";
import type { Detail } from "./adjustments-api";
import { type EditKind, type postingScope, quoteEdit } from "./scoped-edit";

type Scope = NonNullable<ReturnType<typeof postingScope>>;
export type Proposed = {
  kind: EditKind;
  line: string;
  amount: string;
  description: string;
  label: string;
  before: string;
  currency: string;
  calculation: string;
  effect: NonNullable<ReturnType<typeof quoteEdit>>;
};
export function ScopedEditor({
  l,
  d,
  scope,
  initial,
  onReview,
  onDirty,
}: {
  l: Locale;
  d: Detail;
  scope: Scope;
  initial?: import("./AdjustmentStart").EntryInput;
  onReview: (v: Proposed) => void;
  onDirty: (v: boolean) => void;
}) {
  const tr = translator(l);
  const t = (ko: string, en: string, ar: string) =>
    l === "ko" ? ko : l === "ar" ? ar : en;
  const [selected, setSelected] = useState(
    scope.rows.length === 1 ? scope.rows[0].id : "",
  );
  const [kind, setKind] = useState<EditKind>(initial?.kind ?? "discount");
  const [method, setMethod] = useState("fixed");
  const [input, setInput] = useState(initial?.input ?? "");
  const line = scope.rows.find((x) => x.id === selected);
  const bundle = scope.rows[0].bundle;
  const basis = method === "scope" ? scope.subtotal : line?.current;
  const scale = currencyDigits(d.currency);
  const proposal =
    line && basis
      ? quoteEdit(
          kind,
          input,
          method !== "fixed",
          line.current,
          d.total,
          basis,
          scale,
        )
      : null;
  const name = (x: Scope["rows"][number]) =>
    x.bundle
      ? tr("bundle")
      : [x.name, x.sku !== x.name ? x.sku : ""].filter(Boolean).join(" · ");
  const labels = {
    discount: t("추가 할인", "Additional discount", "خصم إضافي"),
    once: t("추가 요금", "Additional charge", "رسوم إضافية"),
    fee: t("이번 달 고정 요금", "This month’s fee", "رسوم هذا الشهر"),
    target_total: tr("target_total"),
  };
  const reset = () => {
    setInput("");
    onDirty(false);
  };
  const methodLabel =
    method === "scope"
      ? t("계정 순액 기준", "Account net", "صافي الحساب")
      : t("항목 순액 기준", "Line net", "صافي البند");
  return (
    <section className="adj-editor">
      <header>
        <strong>
          <bdi>{scope.provider}</bdi>
        </strong>
        <bdi>{scope.account}</bdi>
        <span>
          {t("계정 순액", "Account net", "صافي الحساب")}{" "}
          <Amount currency={d.currency} amount={scope.subtotal} exact />
        </span>
      </header>
      {bundle && (
        <p>
          {t(
            "ERP에 하나로 묶인 서비스입니다. 합계만 조정할 수 있습니다.",
            "ERP combines these services. Only the bundle total can be changed.",
            "يجمع نظام تخطيط الموارد هذه الخدمات. يمكن تعديل المجموع فقط.",
          )}
        </p>
      )}
      <div className="adj-inputs">
        <label>
          {t("반영할 서비스·항목", "Posting service and line", "الخدمة والبند")}
          <select
            value={selected}
            onChange={(e) => {
              if (selected) reset();
              setSelected(e.target.value);
            }}
          >
            {scope.rows.length > 1 && (
              <option value="">
                {t("서비스 선택", "Select a service", "اختر خدمة")}
              </option>
            )}
            {scope.rows.map((x) => (
              <option key={x.id} value={x.id}>
                {name(x)} · {x.current} {d.currency}
                {scope.rows.some((y) => x !== y && name(y) === name(x))
                  ? " · " + x.id
                  : ""}
              </option>
            ))}
          </select>
        </label>
        <label>
          {t("조정 유형", "Adjustment type", "نوع التسوية")}
          <select
            value={kind}
            onChange={(e) => {
              setKind(e.target.value as EditKind);
              setMethod("fixed");
              reset();
            }}
          >
            {Object.entries(labels).map(([k, label]) => (
              <option key={k} value={k}>
                {label}
              </option>
            ))}
          </select>
        </label>
        <label>
          {method === "fixed" ? d.currency : "%"} · {labels[kind]}
          <input
            dir="ltr"
            disabled={!line}
            autoComplete="off"
            inputMode="decimal"
            value={input}
            maxLength={35}
            onChange={(e) => {
              setInput(e.target.value);
              onDirty(!!e.target.value);
            }}
          />
        </label>
      </div>
      {kind !== "fee" && kind !== "target_total" && (
        <details className="adj-percent" key={kind}>
          <summary>{method === "fixed" ? t("비율로 계산", "Calculate by percentage", "الحساب بالنسبة المئوية") : methodLabel + " %"}</summary>
        <label>
          {t("계산 방식", "Basis", "أساس الحساب")}
          <select
            value={method}
            onChange={(e) => {
              setMethod(e.target.value);
              reset();
            }}
          >
            <option value="fixed">{d.currency}</option>
            <option value="percent">
              {t("항목 순액", "Line net", "صافي البند")} %
            </option>
            {scope.rows.length > 1 && (
              <option value="scope">
                {t("계정 순액", "Account net", "صافي الحساب")} %
              </option>
            )}
          </select>
        </label>
        </details>
      )}
      {method === "scope" && (
        <p>
          {t(
            "고정료를 제외한 계정 순액으로 계산해 선택한 항목 한 곳에 반영합니다.",
            "Calculated on the account net excluding the contract fee and posted to the selected line only.",
            "يُحسب على صافي الحساب دون رسوم العقد ويُطبق على البند المحدد فقط.",
          )}
        </p>
      )}
      {line && (
        <p>
          {tr("source")}{" "}
          <Amount amount={line.current} currency={d.currency} exact />{" "}
          {proposal && (
            <>
              {" "}
              · {tr("total")}{" "}
              <Amount amount={proposal.after} currency={d.currency} exact />
            </>
          )}
        </p>
      )}
      {input && !proposal && (
        <p role="alert">
          {t(
            "양수를 입력하세요. 조정 후 항목 금액은 0보다 커야 합니다. 반올림이 필요하면 정액으로 입력하세요.",
            "Enter a positive value. Keep the line above zero. Use a fixed amount if rounding is needed.",
            "أدخل قيمة موجبة مع إبقاء البند فوق الصفر. استخدم مبلغًا ثابتًا عند الحاجة إلى التقريب.",
          )}
        </p>
      )}
      <footer>
        <output>
          {tr("adjustment")}{" "}
          {proposal ? (
            <Amount amount={proposal.delta} currency={d.currency} exact />
          ) : (
            "—"
          )}{" "}
          · {t("예상 세전 합계", "Proposed subtotal", "المجموع قبل الضريبة")}{" "}
          <strong>
            <Amount
              amount={proposal?.net ?? d.total}
              currency={d.currency}
              exact
            />
          </strong>
        </output>
        <Button
          variant="primary"
          blocked={!proposal}
          onClick={() => {
            if (line && proposal)
              onReview({
                kind,
                line: line.id,
                amount:
                  kind === "target_total" ? proposal.after : proposal.delta,
                description: line.bundle ? tr("bundle") : line.name === line.id ? tr("line") : line.name,
                label: labels[kind],
                before: line.current,
                currency: d.currency,
                calculation: method === "fixed" ? "" : methodLabel + " " + basis + " × " + input + "%",
                effect: proposal,
              });
          }}
        >
          <span aria-hidden="true">+ </span>{t("변경 검토", "Review change", "مراجعة التغيير")}
        </Button>
      </footer>
    </section>
  );
}
