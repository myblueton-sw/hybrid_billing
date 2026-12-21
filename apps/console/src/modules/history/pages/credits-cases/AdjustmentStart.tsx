import { useState } from "react";
import type { Locale } from "../../../../shared/types";
import { Amount } from "../../../calculation/pages/billing-runs/RunParts";
import { currencyDigits } from "../../../calculation/pages/billing-runs/runs-model";
import { quoteEdit } from "./scoped-edit";
import { translator } from "./adjustments-copy";

export type EntryInput = { kind: "discount" | "once" | "fee"; input: string };

export function AdjustmentStart({ l, total, currency, onContinue, onDirty }: {
  l: Locale; total: string; currency: string;
  onContinue: (value: EntryInput) => void; onDirty: (dirty: boolean) => void;
}) {
  const t = (ko: string, en: string, ar: string) => l === "ko" ? ko : l === "ar" ? ar : en;
  const tr = translator(l);
  const [kind, setKind] = useState<EntryInput["kind"]>("discount");
  const [input, setInput] = useState("");
  const quote = quoteEdit(kind, input, false, total, total, total, currencyDigits(currency));
  const labels = {
    discount: tr("discount"),
    once: t("추가 요금", "Extra charge", "رسوم إضافية"),
    fee: t("이번 달 고정 요금", "One-time fixed fee", "رسم ثابت لهذا الشهر"),
  };
  return <form className="adjustment-start" onSubmit={e => {
    e.preventDefault();
    if (quote) onContinue({ kind, input });
  }}>
    <fieldset>
      <legend>{t("조정 유형", "Adjustment type", "نوع التسوية")}</legend>
      {(["discount", "once", "fee"] as const).map(k =>
        <label key={k}><input type="radio" name="adjustment-kind" checked={kind === k} onChange={() => setKind(k)} />{labels[k]}</label>
      )}
    </fieldset>
    <label className="entry-amount">
      <span>{t("금액", "Amount", "المبلغ")} · {currency}</span>
      <span className="entry-value" dir="ltr">
        <span aria-hidden="true">{kind === "discount" ? "−" : "+"}</span>
        <input aria-describedby="entry-feedback" aria-invalid={!!input && !quote} inputMode="decimal" autoComplete="off" required maxLength={35} value={input}
          onChange={e => {setInput(e.target.value); onDirty(!!e.target.value);}}/>
      </span>
    </label>
    <output aria-live="polite">
      {t("예상 세전 합계", "Estimated subtotal", "الإجمالي المتوقع قبل الضريبة")}
      <strong>{input && !quote ? "—" : <Amount amount={quote?.net ?? total} currency={currency} exact={false}/>}</strong>
    </output>
    <button className="entry-next" disabled={!quote}>{t("초안 검토", "Review draft", "مراجعة المسودة")}</button>
    <div className="adjustment-hint" id="entry-feedback">
      {input && !quote ? <span role="alert">{t("통화 자릿수에 맞는 양수를 입력하세요. 할인 후 합계는 0보다 커야 합니다.", "Enter a positive amount with valid currency precision. The discounted total must stay positive.", "أدخل مبلغًا موجبًا بدقة العملة. يجب أن يبقى الإجمالي بعد الخصم موجبًا.")}</span>
        : t("초안 생성 후 적용 항목을 확인하세요. 승인 후에만 청구액이 바뀝니다.", "Check the applicable item after creating the draft. Charges change only after approval.", "راجع البند بعد إنشاء المسودة. لا تتغير الرسوم إلا بعد الموافقة.")}
      {!input && <button type="button" onClick={() => onContinue({kind,input})}>{t("금액 없이 초안 시작", "Start draft without an amount", "بدء مسودة دون مبلغ")}</button>}
    </div>
  </form>;
}
