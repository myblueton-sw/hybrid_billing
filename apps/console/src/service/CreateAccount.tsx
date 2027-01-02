import { useState } from "react";
import type { Locale } from "../shared/types";
import { text } from "../shared/copy";
import { accountGrant } from "./account-grant";
import { c } from "./copy";

export const createTitle = (l: Locale) => text(l, "Create account", "계정 만들기", "إنشاء حساب");

export function Invitation({ locale: l, onGrant, back }: { locale: Locale; onGrant: (token: string) => void; back: string }) {
  const t = (en: string, ko: string, ar: string) => text(l, en, ko, ar);
  const [error, setError] = useState(false);
  return <div className="service-columns">
    <section className="service-task account-entry">
      <h1>{t("Join a workspace", "업무 공간 참여", "الانضمام إلى مساحة عمل")}</h1>
      <p className="service-lead">{t(
        "This workspace requires an invitation. Paste the link from your administrator.",
        "이 업무 공간은 초대를 받아야 가입할 수 있습니다. 관리자가 보낸 초대 링크를 붙여 넣으세요.",
        "تحتاج إلى دعوة للانضمام إلى مساحة العمل هذه. ألصق رابط الدعوة من المسؤول.",
      )}</p>
      <form className="account-invite" onSubmit={e => {
        e.preventDefault();
        const input = e.currentTarget.querySelector("input")!;
        const token = accountGrant(input.value, location.origin);
        input.value = "";
        if (!token) setError(true);
        else onGrant(token);
      }}>
        <div className="service-field">
          <label htmlFor="invitation-link">{t("Invitation link", "초대 링크", "رابط الدعوة")}</label>
          <input type="password" id="invitation-link" dir="ltr" autoComplete="off"
            maxLength={2048} aria-invalid={error} onChange={() => setError(false)} />
          {error && <p role="alert" className="service-field-error">{t(
            "Paste the full invitation link for this site.",
            "이 사이트의 초대 링크 전체를 붙여 넣으세요.",
            "ألصق رابط الدعوة الكامل لهذا الموقع.",
          )}</p>}
        </div>
        <button type="submit" className="primary service-submit">{t("Continue with invitation", "초대 링크로 계속", "المتابعة برابط الدعوة")}</button>
      </form>
      <a className="account-return" href={back}>{c.backSignIn(l)}</a>
    </section>
  </div>;
}
