import type { Locale } from "../../../../shared/types";
import { legacyView, visibleTabOf, visibleTabs, type VisibleTab } from "./inbox-model";
import { ix, type InboxKey } from "./inbox-copy";
import { tabLabel } from "./copy";

const labels: Record<VisibleTab, InboxKey> = { pending: "tabPending", decisions: "tabDecided", history: "tabHistory" };

export function tabHref(params: URLSearchParams, view: string): string {
  const next = new URLSearchParams(params);
  for (const k of ["approval-cursor", "approval-snapshot", "approval-permission_revision", "draft-id"]) next.delete(k);
  next.set("view", view);
  return `#/approvals?${next}`;
}

export function InboxTabs({ l, view, params }: { l: Locale; view: string; params: URLSearchParams }) {
  const current = visibleTabOf(view);
  const legacy = legacyView(view);
  return (
    <div className="b09-tabs-wrap">
      <nav className="tab-list b09-tabs" aria-label={ix(l, "tabsLabel")}>
        {visibleTabs.map((t) => (
          <a key={t} href={tabHref(params, t)} aria-current={t === current ? "page" : undefined}>{ix(l, labels[t])}</a>
        ))}
      </nav>
      {legacy && (
        <p className="b09-meta b09-legacy">
          {ix(l, "legacyShown", { view: tabLabel(l, legacy) ?? legacy })}{" "}
          <a href={tabHref(params, current)}>{ix(l, "legacyBack", { tab: ix(l, labels[current]) })}</a>
        </p>
      )}
    </div>
  );
}
