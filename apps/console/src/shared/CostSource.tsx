import type { Locale } from "./types";
import { text as t } from "./copy";
import "./cost-source.css";

export function CostSource({ l, live }: { l: Locale; live: boolean }) {
  function selectSource(aws: boolean) {
    const [path, query] = location.hash.split("?");
    const next = new URLSearchParams(query);
    if (aws) next.set("cost-source", "aws");
    else next.delete("cost-source");
    location.hash = path + "?" + next;
  }
  return (
    <div className="cx-source" role="group" aria-label={t(l,"Cost source","비용 데이터","مصدر التكلفة")}>
      <button type="button" aria-pressed={!live} onClick={()=>selectSource(false)}>{t(l,"Demo data","데모 데이터","البيانات التجريبية")}</button>
      <button type="button" aria-pressed={live} onClick={()=>selectSource(true)}>{t(l,"Live AWS","실제 AWS","AWS الفعلية")}</button>
    </div>
  );
}
