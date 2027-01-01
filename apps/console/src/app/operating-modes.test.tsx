import { scheduleText } from "./schedule-view";
import assert from "node:assert/strict";
import * as nodeModule from "node:module";
import test from "node:test";
import type { ReactNode } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { operatingModeOf, operatingProfiles, type OperatingMode, type OperatingProfile, type Session } from "../service/api";
import { ServiceContext } from "../service/context";
import { planningScreens } from "../planning/registry";
import { inMode, screenLabel, sectionFor, serviceSections } from "./service-ia";
import { pageTitleOf } from "./page-title";
import { summaryOf } from "../modules/operations/pages/overview/summary-api";
import { historyBody, noRunBody, summaryBody } from "../modules/operations/pages/overview/home-fixtures";
import { pageOf } from "../modules/history/pages/activity-history/api";
import { detailOf, listOf } from "../modules/organizations/pages/customer-hub/hub-api";
import { detailBody, listBody, stateDetailBody, stateListBody } from "../modules/organizations/pages/customer-hub/hub-fixtures";
import { typeLabel } from "../modules/organizations/pages/customer-hub/hub-copy";
import { homeCopy } from "../modules/operations/pages/overview/home-copy";
import { pageDescriptionOf } from "./page-title";

const assetStub = /\.(css|svg)(\?.*)?$/;
if (typeof nodeModule.registerHooks === "function") nodeModule.registerHooks({ load: (url, context, next) => (assetStub.test(url) ? { format: "module", source: "export default ''", shortCircuit: true } : next(url, context)) });
else nodeModule.register("data:text/javascript," + encodeURIComponent(`export async function load(url, context, next) { return ${assetStub}.test(url) ? { format: "module", source: "export default ''", shortCircuit: true } : next(url, context); }`));
const { default: ServiceNavigation } = await import("./ServiceNavigation");
const { HomeBody, ScopeBar: HomeScope } = await import("../modules/operations/pages/overview/Screen");
const { ListTable, ScopeBar: HubScope } = await import("../modules/organizations/pages/customer-hub/List");
const { DetailHead, DetailProblem } = await import("../modules/organizations/pages/customer-hub/Detail");
const { CustomerHeader, SummaryBody } = await import("../modules/organizations/pages/customer-hub/Summary");
const { AccountsTab, ApprovalsTab, ChargesTab, InterimTab } = await import("../modules/organizations/pages/customer-hub/DetailTabs");

const locales = ["en", "ko", "ar"] as const;
const index = { ko: 0, en: 1, ar: 2 } as const;
const visible = (html: string) => html.replace(/[⁦-⁩]/g, "").replace(/‑/g, "-").replace(/<[^>]+>/g, " ").replace(/&#x27;/g, "'").replace(/&amp;/g, "&").replace(/\s+/g, " ");
const noop = () => undefined;
const sessionWith = (profile: unknown): Session => ({ user: "u", workspace: "w", role: "administrator", login: "a@b.c", csrf: "c", profile: profile as Session["profile"] });
const within = (profile: unknown, node: ReactNode) =>
  renderToStaticMarkup(<ServiceContext.Provider value={{ session: sessionWith(profile), signOut: noop }}>{node}</ServiceContext.Provider>);

function nav(l: (typeof locales)[number], mode: OperatingMode, active = "U01") {
  return renderToStaticMarkup(
    <ServiceNavigation locale={l} entries={planningScreens} active={active} query={new URLSearchParams()} onNavigate={noop} developer={false} mode={mode} />,
  );
}
const known = (profile: OperatingProfile): OperatingMode => ({ profile, known: true });
const sectionOrder = (html: string) => [...html.matchAll(/data-section="([a-z]+)"/g)].map((m) => m[1]);
const entryRoutes = (html: string, section: string) => {
  const start = html.indexOf(`data-section="${section}"`);
  const end = html.indexOf("data-section=", start + 1);
  return [...html.slice(start, end < 0 ? undefined : end).matchAll(/href="#([^"?]+)/g)].map((m) => m[1]);
};
const route = (id: string) => planningScreens.find((s) => s.id === id)!.path;

test("the section order and each section's membership are the same in every mode; only the in-section order moves", () => {
  const fixed = ["home", "customers", "costs", "billing", "invoices", "reports", "administration"];
  for (const profile of operatingProfiles) {
    for (const l of locales) assert.deepEqual(sectionOrder(nav(l, known(profile))), fixed, `${profile} ${l}`);
    for (const s of serviceSections) assert.deepEqual([...inMode(s.screens, profile)].sort(), [...s.screens.msp].sort(), `${profile} ${s.key}`);
  }
  assert.deepEqual(sectionOrder(nav("en", { profile: "msp", known: false })), fixed);
  const expected: Record<OperatingProfile, Record<string, string[]>> = {
    msp: { customers: ["O04", "O03", "O01", "B04", "B05"], costs: ["S04", "B03", "S02", "B01", "B06", "B07", "S01", "S03", "S06"] },
    single_enterprise: { customers: ["O04", "O01", "O03", "B04", "B05"], costs: ["B03", "S04", "S02", "B01", "B06", "B07", "S01", "S03", "S06"] },
    group: { customers: ["O01", "O04", "O03", "B04", "B05"], costs: ["S04", "B03", "S02", "B01", "B06", "B07", "S01", "S03", "S06"] },
  };
  for (const profile of operatingProfiles) {
    const html = nav("en", known(profile), "O04");
    for (const [section, ids] of Object.entries(expected[profile])) assert.deepEqual(entryRoutes(html, section), ids.map(route), `${profile} ${section}`);
    assert.deepEqual(entryRoutes(html, "billing"), ["B08", "B09", "U02"].map(route), profile);
    assert.deepEqual(entryRoutes(html, "invoices"), ["I01", "I03"].map(route), profile);
  }
  for (const id of ["O02", "B02", "U02", "B10"]) assert.equal(sectionFor(id)?.key, { O02: "customers", B02: "costs", U02: "billing", B10: "invoices" }[id]);
});

test("labels follow the mode, and the menu label equals the page title in every mode and language", () => {
  const html = (profile: OperatingProfile) => visible(nav("en", known(profile), "O04"));
  assert.match(html("msp"), /Customers Customers Contracts Organization structure/);
  assert.match(html("msp"), /Monthly billing Approvals Closing Invoices/);
  assert.match(html("single_enterprise"), /Departments Departments Organization structure Contracts/);
  assert.match(html("single_enterprise"), /Internal cost runs Approvals Closing Statements Internal cost statements/);
  assert.match(html("single_enterprise"), /Costs Cost allocation Cost explorer/);
  assert.match(html("group"), /Group companies Organization structure Group companies Contracts/);
  assert.match(html("group"), /Monthly billing Approvals Closing Invoices Invoices and internal statements/);
  assert.match(visible(nav("ko", known("single_enterprise"), "O04")), /부서 부서 조직 구조 계약/);
  assert.match(visible(nav("ar", known("group"), "O04")), /شركات المجموعة/);
  for (const profile of operatingProfiles)
    for (const l of locales) {
      const rendered = nav(l, known(profile), "O04");
      for (const s of planningScreens) {
        const title = pageTitleOf(l, s.id, profile);
        assert.equal(title, screenLabel(s.id, profile)[index[l]], `${profile} ${l} ${s.id}`);
        const at = rendered.indexOf(`href="#${s.path}"`);
        if (at < 0) continue;
        const label = /<span>([^<]*)<\/span>/.exec(rendered.slice(at))![1];
        assert.equal(label.replaceAll("&amp;", "&"), title, `${profile} ${l} ${s.id}`);
      }
    }
  for (const id of ["B09", "S04", "B04", "M01", "R01"])
    for (const profile of operatingProfiles) assert.deepEqual(screenLabel(id, profile), screenLabel(id), `${id} ${profile}`);
});

test("an unknown or missing profile uses the MSP labels with one notice line; a known profile shows no notice", () => {
  const notice = /class="service-mode-notice" role="note"/g;
  const msp = nav("en", known("msp"));
  for (const raw of [null, undefined, "reseller", "", "MSP"]) {
    const mode = operatingModeOf(sessionWith(raw));
    assert.deepEqual(mode, { profile: "msp", known: false }, String(raw));
    for (const l of locales) {
      const html = nav(l, mode);
      assert.equal([...html.matchAll(notice)].length, 1, `${raw} ${l}`);
      assert.equal(html.replace(/<p class="service-mode-notice"[^>]*>[^<]*<\/p>/, ""), nav(l, known("msp")), `${raw} ${l}`);
    }
  }
  assert.match(visible(nav("en", operatingModeOf(sessionWith(null)))), /Operating profile not set\. Labels follow the MSP layout; amounts are unaffected\./);
  for (const profile of operatingProfiles) assert.equal([...nav("en", operatingModeOf(sessionWith(profile))).matchAll(notice)].length, 0, profile);
  assert.equal([...msp.matchAll(notice)].length, 0);
  assert.deepEqual(operatingModeOf(null), { profile: "msp", known: true });
});

const money = (html: string) => [...visible(html).matchAll(/[+-]?[\d,]+(?:\.\d+)?%?(?: (?:USD|EUR|KRW|JPY))?/g)].map((m) => m[0]);
const actions = (html: string) => ({
  hrefs: [...html.matchAll(/href="([^"]+)"/g)].map((m) => m[1]),
  titles: [...html.matchAll(/title="([^"]+)"/g)].map((m) => m[1]).filter((v) => /^[+-]?[\d.,]+ [A-Z]{3}$/.test(v)),
  kinds: [...html.matchAll(/data-(?:kind|state|count|urgent)="([^"]+)"/g)].map((m) => m[1]),
  buttons: [...html.matchAll(/<(?:button|a)\b/g)].length,
});

test("U01 shows the same amounts and actions in every mode; the run link names the period outside MSP", () => {
  const query = new URLSearchParams("lang=en");
  const recent = { kind: "loaded" as const, entries: pageOf(historyBody).entries };
  for (const l of locales) {
    const render = (profile: unknown) =>
      within(profile, <>
        <HomeScope l={l} summary={summaryOf(summaryBody())} periods={[]} query={query} />
        <HomeBody l={l} summary={summaryOf(summaryBody())} query={query} recent={recent} narrow={false} />
      </>);
    const base = render("msp");
    for (const profile of ["single_enterprise", "group", null] as const) {
      const other = render(profile);
      let comparable = other;
      if (profile) {
        const label = homeCopy(profile).h.openRun(l, { period: summaryOf(summaryBody()).period });
        const link = /<p><a href="[^"]+">([^<]+)<\/a><\/p>/.exec(other);
        assert.ok(link);
        assert.match(visible(link[1]), /2027-01/);
        assert.equal(visible(link[1]), visible(label));
        comparable = other.replace(link[0], "");
      }
      assert.ok(money(base).length > 5 && actions(base).hrefs.length > 3);
      assert.deepEqual(money(comparable), money(base), `${l} ${profile}`);
      assert.deepEqual(actions(other), actions(base), `${l} ${profile}`);
    }
  }
  const text = (profile: unknown) => visible(within(profile, <>
    <HomeScope l="en" summary={summaryOf(summaryBody())} periods={[]} query={query} />
    <HomeBody l="en" summary={summaryOf(summaryBody())} query={query} recent={recent} narrow={false} />
  </>));
  assert.match(text("msp"), /1 customer not calculated/);
  assert.match(text("msp"), /All customers in this workspace\./);
  assert.match(text("single_enterprise"), /1 department not calculated/);
  assert.match(text("single_enterprise"), /All departments in this workspace\./);
  assert.match(text("group"), /1 group company not calculated/);
  assert.match(text(null), /1 customer not calculated/);
  assert.match(visible(within("single_enterprise", <HomeScope l="ko" summary={summaryOf(summaryBody())} periods={[]} query={query} />)), /이 작업 공간의 모든 부서입니다\./);
});

test("O04 shows the same rows, amounts and actions in every mode; only the page nouns change", () => {
  const page = listOf(listBody());
  for (const l of locales) {
    const query = new URLSearchParams("lang=" + l);
    const render = (profile: unknown) =>
      within(profile, <>
        <HubScope l={l} query={query} page={page} periods={[]} busy={false} onRefresh={noop} />
        <ListTable l={l} page={page} rows={page.rows} next="" query={query} width="wide" selected="" more="idle" onMore={noop} />
        <DetailHead l={l} id="sample-le-north" query={query} detail={null} />
      </>);
    const base = render("msp");
    for (const profile of ["single_enterprise", "group", "unknown"]) {
      const other = render(profile);
      assert.ok(money(base).length > 5 && actions(base).hrefs.length > 3);
      assert.deepEqual(money(other), money(base), `${l} ${profile}`);
      assert.deepEqual(actions(other), actions(base), `${l} ${profile}`);
      assert.deepEqual([...other.matchAll(/id="o04-row-([^"]+)"/g)].map((m) => m[1]), [...base.matchAll(/id="o04-row-([^"]+)"/g)].map((m) => m[1]));
    }
  }
  const text = (profile: unknown) => visible(within(profile, <>
    <HubScope l="en" query={new URLSearchParams("lang=en")} page={page} periods={[]} busy={false} onRefresh={noop} />
    <ListTable l="en" page={page} rows={page.rows} next="" query={new URLSearchParams("lang=en")} width="wide" selected="" more="idle" onMore={noop} />
  </>));
  assert.match(text("msp"), /Search customers .* Customers /);
  assert.match(text("single_enterprise"), /Search departments .* Departments /);
  assert.match(text("group"), /Search group companies .* Group companies /);
  assert.match(text("reseller"), /Search customers/);
});

const fixtureNames = (value: unknown, into: Set<string> = new Set()): Set<string> => {
  if (Array.isArray(value)) value.forEach((v) => fixtureNames(v, into));
  else if (value && typeof value === "object")
    for (const [k, v] of Object.entries(value)) {
      if (typeof v === "string" && /name$/.test(k) && v) into.add(v);
      else fixtureNames(v, into);
    }
  return into;
};
const nouns: Record<(typeof locales)[number], { customer: RegExp; run: RegExp }> = {
  en: { customer: /\bcustomers?\b/i, run: /\bbill[- ]runs?\b/i },
  ko: { customer: /고객/, run: /(?<!내부 비용 )청구 실행/ },
  ar: { customer: /عميل|عملاء/, run: /تشغيل(?:ات)? (?:ال)?فوترة/ },
};
const leftover = (text: string, pattern: RegExp) => text.split(/(?<=[.:;!?…|])\s+|\s{2,}/).filter((part) => pattern.test(part));

function homeText(l: (typeof locales)[number], profile: unknown) {
  const query = new URLSearchParams("lang=" + l);
  const recent = { kind: "loaded" as const, entries: pageOf(historyBody).entries };
  return [summaryBody(), noRunBody()].map((body) => visible(within(profile, <>
    <HomeScope l={l} summary={summaryOf(body)} periods={[]} query={query} />
    <HomeBody l={l} summary={summaryOf(body)} query={query} recent={recent} narrow={false} />
  </>))).join(" | ");
}

function hubText(l: (typeof locales)[number], profile: unknown) {
  const query = new URLSearchParams("lang=" + l);
  const parts: string[] = [];
  for (const body of [listBody(), stateListBody(), { ...listBody(), customers: [] }]) {
    const page = listOf(body);
    parts.push(within(profile, <>
      <HubScope l={l} query={query} page={page} periods={[]} busy={false} onRefresh={noop} />
      <ListTable l={l} page={page} rows={page.rows} next="next" query={query} width="wide" selected="" more="failed" onMore={noop} />
      <ListTable l={l} page={page} rows={page.rows} next="" query={query} width="narrow" selected="" more="idle" onMore={noop} />
    </>));
  }
  for (const body of [detailBody(), stateDetailBody()]) {
    const d = detailOf(body);
    parts.push(within(profile, <>
      <DetailHead l={l} id={d.header.id} query={query} detail={d} />
      <CustomerHeader l={l} header={d.header} titleId="t" />
      <SummaryBody l={l} detail={d} query={query} />
      <SummaryBody l={l} detail={d} query={query} pane />
      <AccountsTab l={l} detail={d} />
      <ChargesTab l={l} detail={d} query={query} names={new Map()} />
      <ApprovalsTab l={l} detail={d} query={query} />
      <InterimTab l={l} which="invoices" state={d.invoices} query={query} />
      <InterimTab l={l} which="inquiries" state={d.inquiries} query={query} />
    </>));
  }
  for (const problem of [{ kind: "missing" as const }, { kind: "failed" as const, code: "internal_error" }])
    parts.push(within(profile, <DetailProblem l={l} problem={problem as never} query={query} onRetry={noop} />));
  let text = parts.map(visible).join(" | ");
  const names = [...fixtureNames([listBody(), stateListBody(), detailBody(), stateDetailBody()])].sort((a, b) => b.length - a.length);
  for (const n of names) text = text.split(n).join(" ");
  for (const type of ["external_customer", "group_entity", "internal_unit"]) text = text.split(typeLabel(l, type)).join(" ");
  return text;
}

test("enterprise and group U01 and O04 name no customer, and enterprise names no bill run; MSP keeps both", () => {
  for (const l of locales) {
    for (const profile of ["single_enterprise", "group"] as const) {
      const home = homeText(l, profile);
      const hub = hubText(l, profile);
      const inquiry = profile === "group"
        ? { en: /Select a group company to review inquiries/, ko: /계열사를 선택하면 월별 문의/, ar: /اختر شركة من المجموعة لمراجعة الاستفسارات/ }
        : { en: /Select a department to review inquiries/, ko: /부서를 선택하면 월별 문의/, ar: /اختر قسمًا لمراجعة الاستفسارات/ };
      assert.match(hub, inquiry[l]);
      assert.deepEqual(leftover(home, nouns[l].customer), [], `U01 ${profile} ${l}`);
      assert.deepEqual(leftover(hub, nouns[l].customer), [], `O04 ${profile} ${l}`);
      assert.equal(nouns[l].customer.test(pageDescriptionOf(l, "O04", profile) ?? ""), false, `O04 purpose ${profile} ${l}`);
      if (profile === "single_enterprise") {
        assert.deepEqual(leftover(home, nouns[l].run), [], `U01 run ${l}`);
        assert.deepEqual(leftover(hub, nouns[l].run), [], `O04 run ${l}`);
      }
    }
    assert.match(homeText(l, "msp"), nouns[l].customer, `U01 msp ${l}`);
    assert.match(hubText(l, "msp"), nouns[l].customer, `O04 msp ${l}`);
    assert.match(homeText(l, "msp"), nouns[l].run, `U01 msp run ${l}`);
  }
  assert.match(homeText("en", "single_enterprise"), /Internal cost run .*4 departments in this internal cost run/);
  assert.match(hubText("en", "single_enterprise"), /Departments that need action come first/);
  assert.match(hubText("en", "group"), /Group companies that need action come first.*Status in the bill run/);
});

test("the unknown profile notice shows once on U01 beside the scope line, and never for a known profile", () => {
  const query = new URLSearchParams("lang=en");
  const scope = (profile: unknown) => within(profile, <HomeScope l="en" summary={summaryOf(summaryBody())} periods={[]} query={query} />);
  for (const raw of [null, "reseller"]) {
    const html = scope(raw);
    assert.equal([...html.matchAll(/data-u01-mode-notice/g)].length, 1, String(raw));
    assert.match(visible(html), /All customers in this workspace\..* Operating profile not set\. Labels follow the MSP layout; amounts are unaffected\./);
  }
  for (const profile of operatingProfiles) assert.doesNotMatch(scope(profile), /data-u01-mode-notice/, profile);
  assert.doesNotMatch(renderToStaticMarkup(<HomeScope l="en" summary={summaryOf(summaryBody())} periods={[]} query={query} />), /data-u01-mode-notice/);
});

test("only live AWS and OCI identity holds show SDK profile guidance", () => {
  const item = {
    id: "aws--ops", status: "identity", revision: 1, seconds: 60,
    attempts: 1, next: 0, enabled: true,
  };
  for (const locale of ["ko", "en", "ar"] as const) {
    const { label } = scheduleText(locale, false);
    const generic = label({ ...item, id: "azure--ops" });
    assert.equal(scheduleText(locale, true).label(item), generic);
    for (const provider of ["aws", "oci"]) {
      const source = { ...item, id: provider + "--ops" };
      assert.ok(label(source).includes(provider.toUpperCase()));
      assert.ok(!label(source).includes("ops"));
      for (const state of [{ exhausted: true }, { status: "permission" }, { status: "scope" }]) {
        assert.equal(label({ ...source, ...state }), label({ ...source, ...state, id: "azure" }));
      }
    }
  }
});
