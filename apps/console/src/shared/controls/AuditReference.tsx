import { useState } from "react";
import type { Locale } from "../types";

export function AuditReference({l,value}:{l:Locale;value:string}) {
  const [open,setOpen]=useState(false);
  return <span className="audit-reference">
    <button type="button" className="service-button-link" aria-expanded={open} onClick={()=>setOpen(!open)}>
      {l==="ko"?"참조값":l==="ar"?"المرجع":"Reference"} · <bdi dir="ltr">…{value.slice(-8)}</bdi>
    </button>
    {open && <bdi dir="ltr" className="live-mono">{value}</bdi>}
  </span>;
}
