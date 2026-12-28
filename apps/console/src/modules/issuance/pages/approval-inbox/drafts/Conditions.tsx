import { useEffect, useState } from "react";
import type { Locale } from "../../../../../shared/types";
import { setupReadClient } from "../../../../organizations/pages/contracts/setup/client";
import { changeText } from "../../../../organizations/pages/contracts/setup/changes-copy";
import { protectedFields, type ProtectedSummary } from "../../../../organizations/pages/contracts/setup/protected";
import { stamp } from "../../../../organizations/pages/contracts/live-format";
import { t } from "../copy";
import type { Context } from "./context";
import type { DraftBinding } from "./use-drafts";

export function Conditions({l,session,contract,context}:{l:Locale;session:DraftBinding["session"];contract?:string;context:Context}) {
 const [result,setResult]=useState<{context:Context;session:typeof session;contract:string;summary?:ProtectedSummary}>();
 const {configuration,configuration_digest:digest}=context;
 const allowed=session?.role==="administrator";
 useEffect(()=>{
   if (!allowed || !session || !contract || !configuration || !digest) return;
   let active=true;
   const finish=(summary?:ProtectedSummary)=>{if(active)setResult({context,session,contract,summary});};
   setupReadClient(session).protectedSummary({contract,configuration,digest}).then(finish,()=>finish());
   return ()=>{active=false;};
 },[allowed,session,contract,configuration,digest,context]);
 if (!allowed || !contract || !configuration || !digest) return null;
 if (result?.context!==context || result.session!==session || result.contract!==contract) return <p role="status">{t(l,"Checking settings…","설정 확인 중…","جارٍ التحقق من الإعدادات…")}</p>;
 const s=result.summary;
 if (!s) return <p>{t(l,"Settings unavailable. Check access and refresh.","설정을 조회할 수 없습니다. 권한을 확인하고 다시 조회하세요.","تعذر عرض الإعدادات. تحقق من الصلاحيات ثم حدّث الصفحة.")}</p>;
 return <dl className="live-facts">{protectedFields.map(key=>{
   const f=s.fields[key];
   return <div key={key}><dt>{changeText(l,key)}</dt><dd>
     {f.latestScheduled ? <>{Date.parse(f.latestScheduledEffective)>Date.parse(s.at)
       ? t(l,"Scheduled for","적용 예정","مجدول في")
       : t(l,"Last scheduled date · verify applicability","최근 적용 예정일 · 적용 여부 확인","آخر موعد مجدول · تحقق من السريان")} <bdi>{stamp(l,f.latestScheduledEffective)}</bdi></>
       : f.changes ? t(l,"No scheduled change. Check verification and approval.","적용 일정 없음 · 검증 및 승인 확인","لا يوجد موعد محدد. راجع التحقق والاعتماد.")
       : t(l,"No change visible in this scope. Check the source.","현재 범위에 기록 없음 · 출처 확인","لا تظهر تغييرات ضمن هذا النطاق. تحقق من المصدر.")}
     {!!(f.otherProvenance || f.unownedModule) && <span> · {t(l,"Check records outside this scope","다른 출처의 기록 확인","راجع السجلات خارج هذا النطاق")}</span>}
   </dd></div>;
 })}</dl>;
}
