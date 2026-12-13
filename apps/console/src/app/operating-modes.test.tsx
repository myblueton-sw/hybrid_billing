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
import { historyBody, summaryBody } from "../modules/operations/pages/overview/home-fixtures";
import { pageOf } from "../modules/history/pages/activity-history/api";
import { listOf } from "../modules/organizations/pages/customer-hub/hub-api";
import { listBody } from "../modules/organizations/pages/customer-hub/hub-fixtures";

const assetStub = /\.(css|svg)(\?.*)?$/;
if (typeof nodeModule.registerHooks === "function") nodeModule.registerHooks({ load: (url, context, next) => (assetStub.test(url) ? { format: "module", source: "export default ''", shortCircuit: true } : next(url, context)) });
else nodeModule.register("data:text/javascript," + encodeURIComponent(`export async function load(url, context, next) { return ${assetStub}.test(url) ? { format: "module", source: "export default ''", shortCircuit: true } : next(url, context); }`));
const { default: ServiceNavigation } = await import("./ServiceNavigation");
const { HomeBody, ScopeBar: HomeScope } = await import("../modules/operations/pages/overview/Screen");
const { ListTable, ScopeBar: HubScope } = await import("../modules/organizations/pages/customer-hub/List");
const { DetailHead } = await import("../modules/organizations/pages/customer-hub/Detail");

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
  const fixed = ["home", "billing", "customers", "pricing", "costs", "data", "reports", "administration"];
  for (const profile of operatingProfiles) {
    for (const l of locales) assert.deepEqual(sectionOrder(nav(l, known(profile))), fixed, `${profile} ${l}`);
    for (const s of serviceSections) assert.deepEqual([...inMode(s.screens, profile)].sort(), [...s.screens.msp].sort(), `${profile} ${s.key}`);
  }
  assert.deepEqual(sectionOrder(nav("en", { profile: "msp", known: false })), fixed);
  const expected: Record<OperatingProfile, Record<string, string[]>> = {
    msp: { customers: ["O04", "O03", "O01"], costs: ["S04", "B01", "B03", "B06", "B07"] },
    single_enterprise: { customers: ["O04", "O01", "O03"], costs: ["B03", "S04", "B01", "B06", "B07"] },
    group: { customers: ["O01", "O04", "O03"], costs: ["S04", "B01", "B03", "B06", "B07"] },
  };
  for (const profile of operatingProfiles) {
    const html = nav("en", known(profile), "O04");
    for (const [section, ids] of Object.entries(expected[profile])) assert.deepEqual(entryRoutes(html, section), ids.map(route), `${profile} ${section}`);
    assert.deepEqual(entryRoutes(html, "billing"), ["B08", "B09", "I01", "B11", "I02"].map(route), profile);
  }
  for (const id of ["O02", "B02", "U02", "B10"]) assert.equal(sectionFor(id)?.key, { O02: "customers", B02: "costs", U02: "billing", B10: "billing" }[id]);
});

test("labels follow the mode, and the menu label equals the page title in every mode and language", () => {
  const html = (profile: OperatingProfile) => visible(nav("en", known(profile), "O04"));
  assert.match(html("msp"), /Customers Customers Contracts Organization structure/);
  assert.match(html("msp"), /Bill runs Approvals Invoices/);
  assert.match(html("single_enterprise"), /Departments Departments Organization structure Contracts/);
  assert.match(html("single_enterprise"), /Chargeback runs Approvals Chargeback statements/);
  assert.match(html("single_enterprise"), /Costs Allocation Cost explorer/);
  assert.match(html("group"), /Group companies Organization structure Group companies Contracts/);
  assert.match(html("group"), /Bill runs Approvals Invoices and internal statements/);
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
  titles: [...html.matchAll(/title="([^"]+)"/g)].map((m) => m[1]),
  kinds: [...html.matchAll(/data-(?:kind|state|count|urgent)="([^"]+)"/g)].map((m) => m[1]),
  buttons: [...html.matchAll(/<(?:button|a)\b/g)].length,
});

test("U01 shows the same amounts and actions in every mode; only the customer noun changes", () => {
  const query = new URLSearchParams("lang=en");
  const recent = { kind: "loaded" as const, entries: pageOf(historyBody).entries };
  for (const l of locales) {
    const render = (profile: unknown) =>
      within(profile, <>
        <HomeScope l={l} summary={summaryOf(summaryBody())} periods={[]} query={query} />
        <HomeBody l={l} summary={summaryOf(summaryBody())} query={query} recent={recent} narrow={false} />
      </>);
    const base = render("msp");
    for (const profile of ["single_enterprise", "group", null]) {
      const other = render(profile);
      assert.ok(money(base).length > 5 && actions(base).hrefs.length > 3);
      assert.deepEqual(money(other), money(base), `${l} ${profile}`);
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
