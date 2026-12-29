import {FocusDirectory} from "./FocusDirectory";
import { useState } from "react";
import { text as t } from "../shared/copy";
import type { Locale } from "../shared/types";
import { Button } from "../shared/controls/Button";

import {OwnerInvites} from "./OwnerInvites";
import type {OwnerLedger} from "./owner-book";

export function LedgerStatus({l,busy,reload}:{l:Locale}&OwnerLedger){
 return <div className="owner-record" role="status">{busy?t(l,"Loading…","불러오는 중…","جار التحميل"):t(l,"Check your session and the collection service.","로그인 상태와 수집 서비스 연결을 확인하세요.","تحقق من الجلسة وخدمة الجمع.")}{!busy&&<Button onClick={()=>void reload()}>{t(l,"Retry","다시 시도","إعادة المحاولة")}</Button>}</div>
}
export function AccountSetup({l,...ledger}:{l:Locale}&OwnerLedger){
 const [kind,setKind]=useState<"aws"|"invites">("aws");
  const names={aws:t(l,"FOCUS services","FOCUS 서비스","خدمات FOCUS"),invites:t(l,"Invite users","사용자 초대","دعوة مستخدمين")};

  return <section className="owner-sheet">
    <h2>{t(l,"What would you like to add?","어떤 계정을 추가하시겠어요?","ما الحساب الذي تريد إضافته؟")}</h2>
    <nav className="setup-types">
      {(["aws","invites"] as const).map(key=><Button key={key} aria-pressed={kind===key} variant={kind===key?"primary":"secondary"} onClick={()=>{setKind(key);if(key==="invites"&&!ledger.ready&&!ledger.busy)void ledger.reload();}}>{names[key]}</Button>)}
      <a href={"#/customers?lang="+l+"&billing=business"}>{t(l,"Customer billing account","고객 청구 계정","حساب فوترة العميل")}</a>
    </nav>
    {kind==="invites"&&!ledger.ready&&<LedgerStatus l={l} {...ledger}/>}
    {kind==="aws"?<FocusDirectory l={l} {...ledger}/>:ledger.ready&&<OwnerInvites l={l} {...ledger}/>}
  </section>;
}
