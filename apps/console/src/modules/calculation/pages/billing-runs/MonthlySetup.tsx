import { useEffect, useState } from "react";
import { AdminError, type OrgParty } from "../../../../service/admin";
import { useAdminClient, useService } from "../../../../service/context";
import type { Locale } from "../../../../shared/types";
import { Documents } from "../../../organizations/pages/contracts/setup/Documents";
import { PaymentTerms } from "../../../organizations/pages/contracts/setup/PaymentTerms";
import type { SetupPart } from "../../../organizations/pages/contracts/setup/scope";
import type { Row } from "./runs-api";

type Props = {
  l: Locale;
  row: Row;
  period: string;
  terms: boolean;
  onDirty: (dirty: boolean) => void;
};

export function MonthlySetup({ l, row, period, terms, onDirty }: Props) {
  const service = useService();
  const session = service?.session;
  const api = useAdminClient();
  const [edited, setEdited] = useState(false);
  const [part, setPart] = useState<SetupPart>("settings");
  const [read, setRead] = useState<{ session: typeof session; contract: string; customer: string; period: string; parties: OrgParty[] | null }>();
  const { contract, customer } = row;
  const allowed = session?.role === "administrator";
  const signOut = service?.endSession ?? service?.signOut;
  const t = (ko:string,en:string,ar:string) => l==="ko"?ko:l==="ar"?ar:en;

  useEffect(() => {
    if (!allowed) return;
    let current = true;
    const scope = { session, contract, customer, period };
    async function check() {
      try {
        const detail = await api.contract(contract);
        if (!current) return;
        if (detail === "missing" || detail.contract.id !== contract || detail.contract.buyer !== customer) {
          setRead({ ...scope, parties: null });
          return;
        }
        const org = await api.organizations({ limit: 1 });
        if (current) setRead({ ...scope, parties: org.parties });
      } catch (e) {
        if (!current) return;
        setRead({ ...scope, parties: null });
        if (e instanceof AdminError && e.failure === "unauthenticated") signOut?.();
      }
    }
    void check();
    return () => { current = false; };
  }, [api, allowed, session, contract, customer, period, signOut]);

  const bound = read && read.session === session && read.contract === contract && read.customer === customer && read.period === period;
  if (allowed && !bound) return <p role="status">{t("계약 확인 중…","Checking contract…","جارٍ التحقق من العقد…")}</p>;
  if (!allowed || !session || !signOut || !bound || !read.parties) {
    return <p role="alert">{t("계약과 발행 설정 조회 권한을 확인하세요.","Check the contract and your access to issuance settings.","تحقق من العقد وصلاحية الوصول إلى إعدادات الإصدار.")}</p>;
  }
  const props = { l, session, contract, on: period+"-01", onSignedOut: signOut };
  return <div className="o03-live" onChangeCapture={()=>{setEdited(true); onDirty(true);}}>
    <p><bdi>{contract}</bdi> · <bdi>{period}</bdi></p>
    {terms ? <PaymentTerms {...props}/> : <Documents {...props} parties={read.parties} part={part} onPart={next=>{
      if (next === part || (edited && !window.confirm(t("입력한 내용을 버리고 이동할까요?","Discard unsaved input?","تجاهل المدخلات غير المحفوظة؟")))) return;
      setEdited(false);
      onDirty(false);
      setPart(next);
    }}/>}
  </div>;
}
