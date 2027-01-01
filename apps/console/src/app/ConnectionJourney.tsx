import { useEffect, useRef } from "react";
import { local } from "../planning/copy";
import { planningUrl } from "../planning/routing";
import type { Locale } from "../shared/types";
import { serviceQuery } from "./service-navigation";
import { screenTabText } from "./ScreenTabLabel";
import { t } from "../modules/onboarding/setup/screen-copy";
import "./connection-journey.css";

export type ConnectionPanel = "list" | "sources" | "settlement" | "invoices";

export function connectionPanel(params: URLSearchParams): ConnectionPanel {
  if (params.has("connection") || params.has("view")) return "sources";
  const task = params.get("task");
  return task === "settlement" || task === "invoices" ? task : "list";
}

export function ConnectionNav({
  l,
  params,
  tab,
  views,
  history,
  schedule,
}: {
  l: Locale;
  params: URLSearchParams;
  tab: string;
  views: readonly { key: string; labelKo: string }[];
  history: boolean;
  schedule: boolean;
}) {
  const query = serviceQuery(params, "S01");
  const active =
    connectionPanel(params) === "sources" && tab !== "connections"
      ? tab
      : connectionPanel(params);
  const nav = useRef<HTMLElement>(null);
  useEffect(() => {
    const item = nav.current?.querySelector<HTMLElement>(
      '[aria-current="page"]',
    );
    if (
      item &&
      nav.current &&
      nav.current.scrollWidth > nav.current.clientWidth
    )
      item.scrollIntoView({ inline: "nearest", block: "nearest" });
  }, [active, l]);
  const link = (
    id: string,
    label: string,
    changes: Record<string, string> = {},
    path = "/connections",
  ) => (
    <a
      key={id}
      data-task={id}
      aria-current={active === id ? "page" : undefined}
      href={planningUrl(path, query, changes)}
    >
      {label}
    </a>
  );
  return (
    <nav
      className="connection-nav"
      aria-label={t(l, "journey.title")}
      ref={nav}
    >
      {link("list", t(l, "journey.list"))}
      {schedule &&
        link(
          "schedule",
          t(l, "journey.schedule"),
          { schedule: "1" },
          "/onboarding",
        )}
      {history && link("history", t(l, "journey.history"), {}, "/imports")}
      <details key={active} open={active !== "list"}>
        <summary>{local(l, ["더보기", "More", "المزيد"])}</summary>
        <div>
          {link("sources", t(l, "journey.sources"), { view: "connections" })}
          {views
            .filter((v) => v.key !== "connections")
            .map((v) =>
              link(v.key, screenTabText("S01", l, v), { view: v.key }),
            )}
          {link("settlement", t(l, "journey.settlement"), {
            task: "settlement",
          })}
          {link("invoices", t(l, "journey.invoices"), { task: "invoices" })}
        </div>
      </details>
    </nav>
  );
}
