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
  entries,
  active,
  caseQueue = false,
  searching = false,
  query,
  onNavigate,
  developer,
  mode = { profile: "msp", known: true },
}: {
  locale: Locale;
  entries: PlanningScreen[];
  active?: string;
  caseQueue?: boolean;
  searching?: boolean;
  query: URLSearchParams;
  onNavigate: (path: string, changes?: Record<string, string>) => void;
  developer: boolean;
  mode?: OperatingMode;
}) {
  const profile = mode.profile;
  const [expanded, setExpanded] = useState<Record<string, boolean>>({});
  useEffect(() => {
    const group = sectionFor(active ?? "");
    if (!developer) setExpanded(group ? { [group.key]: true } : {});
  }, [active, developer]);
  const current = active ? parentFor(active) : undefined;
  const allowed = new Set(entries.filter(s=>developer || (caseQueue && s.id==="B11") || !interimScreen(s.id)).map((s) => s.id));
  const currentShown = serviceSections.some((g) =>
    navigationScreenIds(g, allowed, profile).includes(current ?? ""),
  )
    ? current
    : active;
  const render = (s: PlanningScreen) => (
    <a
      key={s.id}
      href={planningUrl(s.path, query)}
      aria-current={s.id === currentShown ? "page" : undefined}
      onClick={(e) => {
        e.preventDefault();
        onNavigate(s.path);
      }}
    >
      <span>{local(locale, screenLabel(s.id, profile))}</span>
      {!(caseQueue && s.id==="B11") && entryUnavailable(s.id) && " "}
      {!(caseQueue && s.id==="B11") && entryUnavailable(s.id) && <NotYetAvailable l={locale} />}
      {developer && <small>{s.id}</small>}
    </a>
  );
  const section = (group: ServiceSection) => {
    const pages = navigationScreenIds(group, allowed, profile).flatMap((id) => {
      const found = entries.find((s) => s.id === id);
      return found ? [found] : [];
    });
    if (!pages.length) return null;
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
        {pages.map(render)}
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
