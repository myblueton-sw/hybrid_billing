import { EntryAlias, invalidAlias } from "./EntryFields";
import { PreviousEntries, type HistoryScope } from "./PreviousEntries";
import { editKind, entryLabels, EntryHint, EntryNote, EntryTypeField, rateOnly, type EntryType } from "./EntryFields";
import { rationaleProblem } from "../../../../shared/preservation/model";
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
  alias:string; input:string; method:string;
  kind: EditKind;
  type: EntryType;
  note: string;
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
  initial, history,
  onReview,
  onDirty,
}: {
  l: Locale;
  d: Detail;
  scope: Scope;
  history:HistoryScope;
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
  const [type, setType] = useState<EntryType>(initial?.type ?? "general");
  const [note, setNote] = useState(initial?.note ?? "");
  const [alias,setAlias]=useState(initial?.alias ?? "");
  const kind = editKind(type);
  const [method, setMethod] = useState<string>(initial?.method ?? (rateOnly(type) ? "percent" : "fixed"));
  const [input, setInput] = useState(initial?.input ?? "");
  const line = scope.rows.find((x) => x.id === selected);
  const bundle = scope.rows[0].bundle;
  const basis = method === "scope" ? scope.rows.length>1 ? scope.subtotal : undefined : line?.current;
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
  const label = entryLabels(l)[type];
  const reset = () => {
    setInput("");
    onDirty(!!note || !!alias);
  };
  const methodLabel =
    method === "scope"
      ? t("계정 순액 기준", "Account net", "صافي الحساب")
      : t("항목 순액 기준", "Line net", "صافي البند");
  return (
    <section className="adj-editor">
      <PreviousEntries l={l} history={history} apply={v=>{
        setSelected(scope.rows.length===1?scope.rows[0].id:"");
        setAlias(v.alias);setNote(v.note);setType(v.type);setInput(v.input);setMethod(v.method);onDirty(true);
      }}/>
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
              if (selected) { setInput(""); onDirty(!!alias||!!note); }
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
        <EntryTypeField l={l} type={type} scoped change={v => {
          setType(v);
          setMethod(rateOnly(v) ? "percent" : "fixed");
          setInput("");
          onDirty(!!alias||!!note);
        }}/>
        <label>
          {method === "fixed" ? d.currency : "%"} · {label}
          <input
            dir="ltr"
            disabled={!line}
            autoComplete="off"
            inputMode="decimal"
            value={input}
            maxLength={35}
            onChange={(e) => {
              setInput(e.target.value);
              onDirty(!!e.target.value || !!note || !!alias);
            }}
          />
        </label>
        <EntryNote l={l} note={note} change={v=>{setNote(v);onDirty(!!v || !!input || !!alias);}}/>
        <EntryAlias l={l} value={alias} change={v=>{setAlias(v);onDirty(!!v||!!input||!!note)}}/>
      </div>
      <EntryHint l={l} type={type}/>
      {(type === "general" || type === "once") && (
        <details className="adj-percent" open={method!=="fixed"} key={kind}>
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
            {method==="scope" && scope.rows.length===1 && <option disabled value="scope">{t("기준 재선택 필요","Choose a new basis","اختر أساسًا جديدًا")}</option>}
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
      {input && line && !proposal && (
        <p role="alert">
          {rateOnly(type) ? t("할인 후 금액은 양수여야 하며 할인액은 통화 자릿수에 맞아야 합니다.", "Keep the line positive and the discount exact at currency precision.", "يجب أن يبقى البند موجبًا وأن يطابق الخصم دقة العملة.") : t(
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
          blocked={!proposal || invalidAlias(alias) || !!rationaleProblem(note)}
          onClick={() => {
            if (line && proposal && !invalidAlias(alias) && !rationaleProblem(note))
              onReview({
                type, note: note.trim(), kind, alias:alias.trim(),input,method,
                line: line.id,
                amount:
                  kind === "target_total" ? proposal.after : proposal.delta,
                description: line.bundle ? tr("bundle") : line.name === line.id ? tr("line") : line.name,
                label,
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
