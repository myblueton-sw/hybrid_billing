import "./remaining-shell.css";
import "../shared/page-header/page-header.css";
import "../shared/review-panel.css";
import "../shared/tabs/tabs.css";
import "./session-cluster.css";
import { useSelectedTabInView } from "../shared/tabs/selected-tab";
import { useService } from "../service/context";
import SessionCluster from "./SessionCluster";
import { useCallback, useRef, useState } from "react";
import type { Locale } from "../shared/types";
import HeaderSelect from "./HeaderSelect";
import ReviewPanel from "../shared/ReviewPanel";
import RemainingScreens from "./RemainingScreens";
import { planningScreens } from "../planning/registry";
import { screenTabText } from "./ScreenTabLabel";
import { PageHeader } from "../shared/page-header/PageHeader";
import { local, titles } from "../planning/copy";
import { purposeOf } from "../planning/purposes";
import logo from "../../../../packages/design-system/assets/logo/hb-lockup-color.svg";
export default function RemainingEntryShell({
  screenId,
  locale: l,
  params,
  view,
  onDirty,
}: {
  screenId: string;
  locale: Locale;
  params: URLSearchParams;
  view: string;
  onDirty: (dirty: boolean) => void;
}) {
  const [state, setState] = useState({ state: "{}", items: [] as string[] });
  const service = useService();
  const tabList = useRef<HTMLElement>(null);
  useSelectedTabInView(tabList, `${screenId}:${view}:${l}`);
  const onState = useCallback(
    (state: string, items: string[]) =>
      setState((old) =>
        old.state === state && old.items.join("|") === items.join("|")
          ? old
          : { state, items },
      ),
    [],
  );
  const path = (id: string) =>
    ({ L01: "/login", L02: "/activate", L03: "/recover" })[
      id as "L01" | "L02" | "L03"
    ] ?? "/login";
  return (
    <div className="entry-shell remaining-entry-shell">
      {service && (
        <header className="remaining-entry-session">
          <SessionCluster l={l} session={service.session} onSignOut={service.signOut} />
        </header>
      )}
      <main id="main" className="entry-main remaining-entry-main" tabIndex={-1}>
        <a className="brand remaining-entry-brand" dir="ltr" href={`#/login?lang=${l}`}>
          <img
            className="brand-logo"
            src={logo}
            width="155"
            height="32"
            alt="Hybrid Billing"
          />
        </a>
        <div className="remaining-entry-card">
          <PageHeader
            l={l}
            crumbs={[]}
            title={local(l, titles[screenId])}
            description={purposeOf(l, screenId)}
            review={params.get("review") === "1" && (
              <ReviewPanel
                screen={screenId}
                locale={l}
                context={JSON.stringify({
                  mode: "unconnected",
                  audience: "unauthenticated",
                  view,
                  state: state.state,
                })}
                items={state.items}
              />
            )}
          />
          <nav
            ref={tabList}
            className="tab-list planning-tabs"
            aria-label={local(l, ["화면 보기", "Screen views", "عروض الشاشة"])}
          >
            {planningScreens
              .find((s) => s.id === screenId)
              ?.tabs.map((tab) => (
                <a
                  key={tab.key}
                  data-label={screenTabText(screenId, l, tab)}
                  aria-current={view === tab.key ? "page" : undefined}
                  href={`#${path(screenId)}?${new URLSearchParams({ lang: l, view: tab.key })}`}
                >
                  {screenTabText(screenId, l, tab)}
                </a>
              ))}
          </nav>
          <div id="content">
            <RemainingScreens
              screenId={screenId}
              locale={l}
              params={params}
              view={view}
              audience="unauthenticated"
              onState={onState}
              onDirty={onDirty}
            />
          </div>
        </div>
      </main>
      <footer className="entry-footer remaining-entry-footer">
        <nav aria-label={local(l, ["로그인 화면", "Sign-in screens", "شاشات الدخول"])}>
          {["L01", "L02", "L03"].map((id) => (
            <a key={id} href={`#${path(id)}?lang=${l}`}>
              {local(l, titles[id])}
            </a>
          ))}
        </nav>
        <span className="remaining-entry-status">
          {local(l, [
            "인증 서비스 미연결",
            "Identity service not connected",
            "خدمة الهوية غير متصلة",
          ])}
        </span>
        <HeaderSelect
          label={local(l, ["언어", "Language", "اللغة"])}
          value={l}
          options={[
            { value: "ko", label: "한국어" },
            { value: "en", label: "English (US)" },
            { value: "ar", label: "العربية (الإمارات)" },
          ]}
          onChange={(lang) => {
            const p = new URLSearchParams(params);
            p.set("lang", lang);
            location.hash = "#" + path(screenId) + "?" + p.toString();
          }}
        />
      </footer>
    </div>
  );
}
