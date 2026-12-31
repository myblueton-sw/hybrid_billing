import { scheduleProfiles } from "./schedule-profiles";
import { providerNames } from "./provider-names";
import { test } from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { createElement } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { billingContext, serviceQuery } from "./service-navigation";
import {
  serviceSections,
  contextualGroups,
  navigationScreenIds,
  relatedScreens,
  outsideServiceNavigation,
  sectionFor,
  parentFor,
  screenLabel,
} from "./service-ia";
import { planningScreens } from "../planning/registry";
import { pageTitleOf } from "./page-title";
import ServiceNavigation from "./ServiceNavigation";

test("business navigation preserves service mode and shared scope without leaking object context", () => {
  const q = serviceQuery(
    new URLSearchParams(
      "lang=ar&service=local&review=1&overview-period=2026-10&ov-currency=USD&snapshot=secret&connection=old&ordinal=3&view=activation",
    ),
    "U01",
  );
  assert.equal(serviceQuery(new URLSearchParams("cycle-month=2026-01"),"S04").get("cycle-month"),"2026-01");
  assert.equal(serviceQuery(new URLSearchParams("cycle-month=other"),"S04").has("cycle-month"),false);
  const demo = serviceQuery(new URLSearchParams("exercise=1&portfolio=group&returnMonth=2025-11&unit=example"), "S04");
  assert.equal(demo.get("portfolio"), "group");
  assert.equal(demo.get("returnMonth"), "2025-11");
  assert.equal(demo.has("unit"), false);
  assert.equal(serviceQuery(new URLSearchParams("portfolio=group&returnMonth=2025-11"), "S04").has("portfolio"), false);
  assert.equal(q.get("service"), "local");
  assert.equal(q.get("period"), "2026-10");
  assert.equal(q.get("ccy"), "USD");
  assert.equal(q.get("lang"), "ar");
  assert.equal(q.get("review"), "1");
  for (const k of ["snapshot", "connection", "ordinal", "view"])
    assert.equal(q.has(k), false);
});

test("the billing-centered sections come in one fixed order with the design's entries", () => {
  assert.deepEqual(
    serviceSections.map((s) => s.key),
    ["home", "customers", "costs", "billing", "invoices", "reports", "administration"],
  );
  assert.deepEqual(
    Object.fromEntries(serviceSections.map((s) => [s.key, s.screens.msp])),
    {
      home: ["U01"],
      billing: ["B08", "B09", "U02"],
      customers: ["O04", "O03", "O01", "B04", "B05"],
      invoices: ["I01", "B11", "I02"],
      costs: ["S04", "B01", "B03", "B06", "B07", "S02", "S01", "S03", "S06"],
      reports: ["R01", "R02"],
      administration: ["M01", "P02", "P01"],
    },
  );
});

test("every registered screen has exactly one place: a section entry, a contextual child or outside the side navigation", () => {
  const ids = [
    ...serviceSections.flatMap((s) => s.screens.msp),
    ...contextualGroups.flatMap((g) => g.screens),
    ...outsideServiceNavigation,
  ];
  assert.equal(ids.length, 50);
  assert.equal(new Set(ids).size, 50);
  assert.deepEqual([...ids].sort(), planningScreens.map((s) => s.id).sort());
});

test("contextual children follow the job that starts them", () => {
  const parents: Record<string, string> = {
    B10: "I01",
    I04: "I02",
    I03: "I02",
    B02: "B01",
    S05: "S03",
    U04: "U01",
    O02: "O01",
  };
  for (const [child, parent] of Object.entries(parents)) assert.equal(parentFor(child), parent, child);
  for (const top of ["B06", "B07", "I02"]) assert.equal(parentFor(top), top, top);
  assert.equal(sectionFor("I03")?.key, "invoices");
  assert.equal(sectionFor("S05")?.key, "costs");
  assert.equal(sectionFor("B02")?.key, "costs");
  assert.equal(relatedScreens("I01").includes("I03"), false);
  assert.deepEqual(relatedScreens("I02"), ["I03", "I04"]);
  assert.deepEqual(relatedScreens("S03"), ["S05"]);
});

test("allowed contextual children retain an entry without a permitted parent", () => {
  for (const child of ["B02", "I03", "O02", "R02", "M03", "S05"]) {
    const section = sectionFor(child)!;
    assert.deepEqual(navigationScreenIds(section, new Set([child])), [child]);
  }
  assert.deepEqual(navigationScreenIds(serviceSections[5], new Set()), []);
});

function renderNav(l: "en" | "ko" | "ar", active: string, query = "") {
  return renderToStaticMarkup(
    createElement(ServiceNavigation, {
      locale: l,
      entries: planningScreens,
      active,
      query: new URLSearchParams(query),
      onNavigate: () => undefined,
      developer: false,
    }),
  );
}

test("every route appears at most once in the rendered navigation", () => {
  for (const l of ["en", "ko", "ar"] as const) {
    const html = renderNav(l, "I03");
    const routes = [...html.matchAll(/href="#([^"?]+)/g)].map((m) => m[1]);
    assert.equal(routes.length, new Set(routes).size, l);
    assert.ok(routes.includes("/handoffs"));
    for(const route of ["/credits-cases","/submissions","/exports","/billing-findings","/demo"]) assert.ok(!routes.includes(route));
    assert.equal([...html.matchAll(/aria-current="page"/g)].length, 1, l);
    assert.doesNotMatch(html, /Billing inquiries|청구 문의|استفسارات الفوترة/);
  }
});

test("the menu label equals the page title for every screen in every language", () => {
  for (const l of ["en", "ko", "ar"] as const) {
    const html = renderNav(l, "U01");
    for (const s of planningScreens) {
      const title = pageTitleOf(l, s.id);
      assert.equal(title, screenLabel(s.id)[l === "ko" ? 0 : l === "en" ? 1 : 2], s.id);
      if (!html.includes(`href="#${s.path}"`)) continue;
      const entry = html.slice(html.indexOf(`href="#${s.path}"`));
      const label = /<span>([^<]*)<\/span>/.exec(entry)![1];
      assert.equal(label.replaceAll("&amp;", "&"), title, `${l} ${s.id}`);
    }
  }
});

test("menu entries carry the design's billing-centered names", () => {
  const html = renderNav("en", "U01");
  for (const name of ["Home", "Monthly billing", "Approvals", "Invoices", "File handoff", "Customers", "Contracts", "Organization structure", "Pricing rules", "Cost explorer", "Reports"])
    assert.match(html, new RegExp(`<span>${name}</span>`), name);
  assert.equal(pageTitleOf("en", "U04"), "All actions needed");
  assert.equal(pageTitleOf("en", "B10"), "Billing coverage trace");
  assert.equal(pageTitleOf("ar", "B08"), "الفوترة الشهرية");
  assert.equal(pageTitleOf("ko", "S04"), "비용 탐색기");
  assert.equal(pageTitleOf("en", "S06"), "Reconciliation");
  assert.equal(pageTitleOf("ko", "B08"), "월별 청구");
});

test("the page header, the document title and the menu search read the same label source as the menu", () => {
  const app = readFileSync(new URL("./App.tsx", import.meta.url), "utf8");
  assert.match(app, /const pageTitle = .*navigationId \? pageTitleOf\(l, navigationId, operating\.profile\) : "";/);
  assert.match(app, /document\.title = `\$\{pageTitle \|\| "Hybrid Billing"\} · Hybrid Billing`;/);
  assert.match(app, /\$\{local\(l, screenLabel\(s\.id, operating\.profile\)\)\} \$\{costSearchTerms\(operating\.profile,s\.id,true\)\} \$\{privateAdmin && s\.id==="B03"\?local\(l,\[.*?\]\):""\} \$\{s\.id\}`/);
  assert.match(app, /mode=\{operating\}/);
  assert.match(app, /title=\{pageTitle\}/);
  assert.equal(app.includes("navigationLabels"), false);
});

test("monthly billing returns from closing and reconciliation to the selected contract only", () => {
  const params = new URLSearchParams("row=media&snapshot=unrelated");
  for (const id of ["U02", "S06"]) {
    const next = billingContext("B08", id, params, "2027-01");
    assert.deepEqual(next.changes, {"bill-month":"2027-01","bill-contract":"media"});
    assert.deepEqual(billingContext(id,"B08",new URLSearchParams(next.changes)), {suffix:"/2027-01",changes:{row:"media"}});
    assert.deepEqual(billingContext(id,"B08",new URLSearchParams("bill-month=2027-13&bill-contract=media")), {suffix:"",changes:{}});
  }
  assert.deepEqual(billingContext("B08","O04",params,"2027-01").changes,{});
});

import { operationLinks } from "./operation-links";
test("operation shortcuts target registered screens without self-links", () => {
  const ids = new Set<string>(planningScreens.map(s => s.id));
  for (const [source, targets] of Object.entries(operationLinks)) {
    assert.ok(ids.has(source), source);
    assert.equal(new Set([source, ...targets]).size, targets.length + 1);
    for (const target of targets) assert.ok(ids.has(target), target);
  }
});

test("return from pricing only restores the same contract", () => {
  for(const source of ["B04","O03"]) {
    const q=new URLSearchParams("bill-month=2027-01&bill-contract=media&contract=media");
    assert.deepEqual(billingContext(source,"B08",q),{suffix:"/2027-01",changes:{row:"media"}});
    q.set("contract","retail");
    assert.deepEqual(billingContext(source,"B08",q),{suffix:"",changes:{}});
  }
});

test("scheduled profiles cover every provider with runtime requirements in all locales", () => {
  for (const locale of ["ko", "en", "ar"] as const) {
    const profiles = scheduleProfiles(locale);
    assert.equal(Object.keys(profiles).length, 21);
    assert.deepEqual(Object.keys(profiles).sort(), Object.keys(providerNames).sort());
    assert.match(profiles.pinecone.access, /Enterprise API/);
    assert.match(profiles.magalu.access, /tally-consumption-api/);
    assert.match(profiles.gcp.access, /jobs.create.*tables.getData/);
    assert.doesNotMatch(profiles.aws.access, /IAM/);
    for (const profile of Object.values(profiles)) {
      assert.ok(profile.scope && profile.method && profile.access);
      assert.doesNotMatch(profile.access, /CSV/);
    }
  }
});
