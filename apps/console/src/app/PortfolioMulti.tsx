import { useId, useRef, useState } from "react";
import type { Translator } from "./portfolio-model";
import "./portfolio-multi.css";

export function summarizeSelection(value: string, labels?: Map<string, string>) {
  const ids = value.split("|");
  const first = ids.slice(0, 5).map(k => labels?.get(k) ?? k).join(", ");
  return ids.length > 5 ? first + " +" + (ids.length - 5) : first;
}

export function inScope(value: string, id: string) {
  return !value || value.toLowerCase().split("|").includes(id.toLowerCase());
}

export function PortfolioMulti({field, label, value, options, change, t, first=false, single=false}: {
  field: string; label:string; value:string; options:Map<string,string>;
  change:(next:string)=>void; t: Translator; first?:boolean; single?:boolean;
}) {
  const id=useId();
  const trigger=useRef<HTMLButtonElement>(null);
  const [open,toggle]=useState(false);
  const [query,search]=useState("");
  const [limit,show]=useState(50);
  const picked=value?value.split("|"):[];
  const all=t("All","전체","الكل");
  const summary=picked.length>1?t(picked.length+" selected",picked.length+"개 선택", "المحدد "+picked.length):options.get(value)||value||all;
  const close=()=>{toggle(false);search("");show(50)};
  const results=open?[...new Map([...picked.map(k=>[k,options.get(k)??k] as const),...options])].filter(([k,v])=>(k+" "+v).toLowerCase().includes(query.trim().toLowerCase())):[];
  return <div className={"pf-multi"+(first?" pf-find":"")} data-field={field}
    onBlur={e=>{if(!e.currentTarget.contains(e.relatedTarget)) close()}}
    onKeyDown={e=>{if(e.key==="Escape"&&open){e.preventDefault();e.stopPropagation();close();trigger.current?.focus()}}}>
    <span id={id}>{label}</span>
    <button ref={trigger} type="button" aria-expanded={open} aria-labelledby={id+" "+id+"-summary"} aria-controls={open?id+"-choices":undefined}
      onClick={()=>{if(open)close();else toggle(true)}}>
      <span id={id+"-summary"}>{summary}</span><svg viewBox="0 0 16 16" width="16" height="16" aria-hidden="true"><path d="M3 6l5 5 5-5" fill="none" stroke="currentColor" strokeWidth="1.5"/></svg>
    </button>
    {open&&<div className="pf-options" id={id+"-choices"} role="group" aria-labelledby={id}>
      <input autoFocus type="search" aria-label={label+" "+t("Search","검색","بحث")} placeholder={t("Name or ID","이름 또는 ID","الاسم أو المعرّف")} value={query}
        onChange={e=>{e.stopPropagation();search(e.target.value);show(50)}}
        onCompositionStart={e=>e.stopPropagation()} onCompositionEnd={e=>e.stopPropagation()}
        onKeyDown={e=>{if(e.key==="Enter"){e.preventDefault();if(!e.nativeEvent.isComposing&&results.length===1)e.currentTarget.parentElement?.querySelector<HTMLInputElement>('input[data-choice]')?.click()}}}/>
      {!single && <label><input type="checkbox" checked={!value} onChange={()=>change("")}/>{all}</label>}
      {picked.length>=32&&<span role="status">{t("Up to 32 selections","최대 32개 선택","حتى 32 اختيارًا")}</span>}
      {results.slice(0,limit).map(([k,v])=><label key={k}>
        <input type={single ? "radio" : "checkbox"} name={single ? id : undefined} data-choice={k} checked={picked.includes(k)} disabled={picked.length>=32&&!picked.includes(k)}
          onChange={e=>{if(single){change(k);close();trigger.current?.focus();return}change((e.target.checked?[...picked,k]:picked.filter(x=>x!==k)).join("|"))}}/>
        <span>{v}{field==="customer"&&v!==k&&<small> · <bdi>{k}</bdi></small>}</span>
      </label>)}
      {!results.length&&<span role="status">{t("No matches","일치하는 항목 없음","لا توجد نتائج")}</span>}
      {results.length>limit&&<button type="button" onClick={()=>show(limit+50)}>{t("Show more","더 보기","عرض المزيد")}</button>}
    </div>}
  </div>
}
