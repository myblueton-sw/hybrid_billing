import { t as connectionText } from "../modules/onboarding/setup/screen-copy";
import { collectionScope } from "./service-navigation";
import { analysisTitle, invoiceTitle } from "./owner-book";
import { useService } from "../service/context";
import { useEffect, useState } from "react";
import type { Locale } from "../shared/types";
import type { PlanningScreen } from "../planning/registry";
import { local } from "../planning/copy";
import { planningUrl } from "../planning/routing";
import type { OperatingMode } from "../service/api";
import {
  serviceSections,
  sectionFor,
  parentFor,
  navigationScreenIds,
  screenLabel,
  contextualGroups,
  inMode,
  type ServiceSection,
} from "./service-ia";
import { shellCopy } from "./shell-copy";
import { interimScreen } from "./interim-panels";
import { NotYetAvailable } from "./InterimPanel";

export function entryUnavailable(id: string): boolean {
  const children = contextualGroups.find((g) => g.parent === id)?.screens ?? [];
  return interimScreen(id) && children.every((child) => interimScreen(child));
}
export default function ServiceNavigation({
  locale,
  unified=false,
  ledger=false,
  business=false,
  entries,
  active,
  caseQueue = false,
  searching = false,
  query,
  collection,
  onNavigate,
  developer,
  mode = { profile: "msp", known: true },
}: {
  locale: Locale;
  unified?:boolean;
  ledger?:boolean;
  business?:boolean;
  entries: PlanningScreen[];
  active?: string;
  caseQueue?: boolean;
  searching?: boolean;
  query: URLSearchParams;
  collection?: URLSearchParams;
  onNavigate: (path: string, changes?: Record<string, string>) => void;
  developer: boolean;
  mode?: OperatingMode;
}) {
  const schedule = (path: string) => collection ? collectionScope(collection, path) : {};
  const privateAdmin = useService()?.ownerCosts;
  const profile = mode.profile;
  const [expanded, setExpanded] = useState<Record<string, boolean>>({});
  useEffect(() => {
    const group = sectionFor(active ?? "");
    if (!developer) setExpanded(group ? { [group.key]: true } : {});
  }, [active, developer]);
  const current = unified && active === "S02" ? "S01" : active ? parentFor(active) : undefined;
  const allowed = new Set(entries.filter(s=>developer || (caseQueue && s.id==="B11") || !interimScreen(s.id)).map((s) => s.id));
  const currentShown = serviceSections.some((g) =>
    navigationScreenIds(g, allowed, profile).includes(current ?? ""),
  )
    ? current
    : active;
  if(privateAdmin) {
    const menu=business?["O04","O03","I01","S02"]:["U01","I01","S04","B03","B08","S01","S02","S03","R01"];
    return <nav className="service-navigation" aria-label={local(locale,["서비스 메뉴","Service navigation","تنقل الخدمة"])}>
      <div className="service-business">{menu.map(id=>{
        const entry=entries.find(s=>s.id===id);
        if(!entry)return null;
        const changes={billing:business?"business":"",...schedule(entry.path)};
        return <div key={id} className="service-direct" data-owner-item={id} data-section={id==="S03"?"data":id==="I01"?"billing":sectionFor(id)?.key}>
          <a href={planningUrl(entry.path,query,changes)} aria-current={active===id?"page":undefined} onClick={e=>{e.preventDefault();onNavigate(entry.path,changes);}}>
            <span>{id==="B08"?local(locale,["월 정산","Monthly settlement","التسوية الشهرية"]):id==="B03"?local(locale,["서비스별 비용","Costs by service","التكاليف حسب الخدمة"]):id==="R01"?analysisTitle(locale):id==="I01"?invoiceTitle(locale,business):id==="S02"?local(locale,["계정 추가","Add account","إضافة حساب"]):local(locale,screenLabel(id,profile))}</span>
          </a>
        </div>;
      })}</div>
    </nav>;
  }
  const render = (s: PlanningScreen) => (
    <a
      key={s.id}
      href={planningUrl(s.path, query, schedule(s.path))}
      aria-current={s.id === currentShown ? "page" : undefined}
      onClick={(e) => {
        e.preventDefault();
        onNavigate(s.path, schedule(s.path));
      }}
    >
      <span>{unified && s.id==="S01" ? connectionText(locale,"journey.title") : ledger && s.id==="B08"?local(locale,["월 정산","Monthly settlement","التسوية الشهرية"]):ledger && s.id==="B01"?local(locale,["공통 비용","Shared costs","التكاليف المشتركة"]):ledger&&s.id==="I01"?local(locale,["청구서 목록","Invoice list","قائمة الفواتير"]):local(locale, screenLabel(s.id, profile))}</span>
      {!(caseQueue && s.id==="B11") && entryUnavailable(s.id) && " "}
      {!(caseQueue && s.id==="B11") && entryUnavailable(s.id) && <NotYetAvailable l={locale} />}
      {developer && <small>{s.id}</small>}
    </a>
  );
  const section = (group: ServiceSection) => {
    const pages = navigationScreenIds(group, allowed, profile).flatMap((id) => {
      if (unified && id === "S02" && allowed.has("S01")) return [];
      const found = entries.find((s) => s.id === id);
      return found ? [found] : [];
    });
    if (!pages.length) return null;
    const compact = group.key === "costs" && !searching && !developer;
    const common = ["S04", "B03", unified && allowed.has("S01") ? "S01" : "S02"];
    const additional = compact ? pages.filter(s => !common.includes(s.id)) : [];
    if (group.direct)
      return (
        <div key={group.key} data-section={group.key} className="service-direct">
          {pages.map(render)}
        </div>
      );
    return (
      <details
        key={group.key}
        data-section={group.key}
        open={
          searching || (expanded[group.key] ??
          (developer || (!Object.keys(expanded).length && pages.some((s) => s.id === currentShown))))
        }
      >
        <summary
          onClick={(e) => {
            e.preventDefault();
            const node = e.currentTarget.parentElement as HTMLDetailsElement;
            const open = !node.open;
            setExpanded((old) => ({ ...(developer ? old : {}), [group.key]: open }));
          }}
        >
          {local(locale, inMode(group.label, profile))}
        </summary>
        {(compact ? pages.filter(s => common.includes(s.id)) : pages).map(render)}
        {additional.length > 0 && (
          <details className="service-more" key={currentShown} open={additional.some(s => s.id === currentShown)}>
            <summary>{local(locale, ["기타 비용 도구", "More cost tools", "أدوات تكلفة أخرى"])} ({additional.length})</summary>
            {additional.map(render)}
          </details>
        )}
      </details>
    );
  };
  return (
    <nav
      className="service-navigation"
      aria-label={local(locale, [
        "서비스 메뉴",
        "Service navigation",
        "تنقل الخدمة",
      ])}
    >
      {!mode.known && (
        <p className="service-mode-notice" role="note">
          {shellCopy.profileUnset(locale)}
        </p>
      )}
      <div className="service-business">{serviceSections.filter(g=>g.key!=="administration").map(section)}</div>
      <div className="service-administration">{serviceSections.filter(g=>g.key==="administration").map(section)}</div>
    </nav>
  );
}
