import { useEffect, useRef, useState } from "react";
import type { Locale } from "../shared/types";
import { text } from "../shared/copy";
import { accountGrant } from "./account-grant";
import { ownerConsole } from "./owner";
import { c } from "./copy";

export const createTitle = (l: Locale) => text(l, "Create account", "계정 만들기", "إنشاء حساب");

export type Grant = { token: string; owner: boolean; purpose: "activate" | "set" };

export function CreateAccount({ locale: l, onGrant, back }: { locale: Locale; back: string; onGrant: (grant: Grant) => void }) {
  const t = (en: string, ko: string, ar: string) => text(l, en, ko, ar);
  const [error, setError] = useState<Grant["purpose"] | null>(null);
  const [reading, setReading] = useState(false);
  const sequence = useRef(0);
  const invitation = useRef<HTMLInputElement>(null);
  useEffect(() => () => { sequence.current++; }, []);

  function accept(value: string, purpose: Grant["purpose"]) {
    const grant = accountGrant(value, location.origin, ownerConsole);
    if (!grant || (grant.owner && purpose !== "activate")) {
      setError(purpose);
      return;
    }
    onGrant({ ...grant, purpose });
  }

  async function readFile(file: File) {
    const id = ++sequence.current;
    setError(null);
    setReading(true);
    let value = "";
    try {
      if (file.size <= 2048) value = await file.text();
    } catch {
      value = "";
    }
    if (id !== sequence.current) return;
    setReading(false);
    accept(value, "activate");
  }

  return <div className="service-columns">
    <section className="service-task account-entry">
      <h1>{createTitle(l)}</h1>
      <p className="service-lead">{t(
        "Use the activation file for a new installation or an invitation from your workspace administrator.",
        "처음 설치했다면 활성화 파일을 선택하세요. 기존 업무 공간에 참여하려면 관리자가 보낸 초대 링크를 사용하세요.",
        "لإعداد تثبيت جديد، اختر ملف التفعيل. للانضمام إلى مساحة عمل موجودة، استخدم رابط الدعوة من المسؤول.",
      )}</p>
      <div className="service-field">
        <label htmlFor="activation-file">{t("First administrator activation file", "최초 관리자 활성화 파일", "ملف تفعيل حساب المسؤول الأول")}</label>
        <p className="service-hint" id="file-help">{t(
          "Select activation.txt in the installation data directory.",
          "설치 데이터 폴더에서 activation.txt를 선택하세요.",
          "اختر ملف activation.txt من مجلد بيانات التثبيت.",
        )}</p>
        <div className="account-file">
          <span aria-hidden="true">{t("Choose activation file", "활성화 파일 선택", "اختيار ملف التفعيل")}</span>
          <input id="activation-file" type="file" accept=".txt,text/plain" aria-describedby="file-help"
          aria-invalid={error === "activate"} onChange={e => {
            const file = e.currentTarget.files?.[0];
            e.currentTarget.value = "";
            if (file) void readFile(file);
          }} />
        </div>
        {reading && <span role="status">{c.checking(l)}</span>}
        {error === "activate" && <p role="alert" className="service-field-error">{t(
          "Choose the activation file for this installation.",
          "이 설치 환경에서 만든 활성화 파일을 선택하세요.",
          "اختر ملف التفعيل الخاص بهذا التثبيت.",
        )}</p>}
      </div>
      <form className="account-invite" onSubmit={e => {
        e.preventDefault();
        sequence.current++;
        setReading(false);
        const input = invitation.current!;
        const value = input.value;
        input.value = "";
        accept(value, "set");
      }}>
        <div className="service-field">
          <label htmlFor="invitation-link">{t("Invitation link", "초대 링크", "رابط الدعوة")}</label>
          <input type="password" id="invitation-link" ref={invitation} dir="ltr" autoComplete="off"
            maxLength={2048} aria-invalid={error === "set"} onChange={() => {
              sequence.current++;
              setReading(false);
              setError(null);
            }} />
          {error === "set" && <p role="alert" className="service-field-error">{t(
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
