import { test } from "node:test";
import assert from "node:assert/strict";
import { createElement } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { SentenceRef } from "./TechnicalRef";
import { StorageText } from "../../modules/administration/pages/integrations/live-format";
import { k as p02 } from "../../modules/administration/pages/integrations/live-copy";
import { DecisionSub, PopulationNote } from "../../modules/administration/pages/retention/live-format";

const closedRef = (html: string, code: string) => {
  assert.match(html, /<details class="tech-ref"><summary>Technical reference<\/summary>/);
  assert.ok(!/<details[^>]* open/.test(html));
  assert.ok(html.includes(`<bdi dir="ltr" class="tech-ref-code">${code}</bdi>`));
  assert.ok(html.indexOf("Unknown") < html.indexOf("<details"));
};

test("an unknown code reads Unknown in the sentence and keeps the code in a closed technical reference after it", () => {
  const html = renderToStaticMarkup(createElement("div", null, createElement(SentenceRef, { l: "en", code: "odd_code", children: "Kind: Unknown" })));
  assert.equal(html.startsWith("<div>Kind: Unknown<details"), true);
  closedRef(html, "odd_code");
});

test("a known or empty code renders the sentence alone", () => {
  const html = renderToStaticMarkup(createElement("div", null, createElement(SentenceRef, { l: "en", code: "", children: "Kind: install" })));
  assert.equal(html, "<div>Kind: install</div>");
});

test("storage text, counted population and decision record follow the sentence reference pattern", () => {
  const storage = { namespace: "n", owner: "o", retention_days: 30, deletion: "shred_later", migration: "none" };
  const unknownStorage = renderToStaticMarkup(createElement("div", null, createElement(StorageText, { l: "en", s: storage })));
  closedRef(unknownStorage, "shred_later");
  const knownStorage = renderToStaticMarkup(createElement("div", null, createElement(StorageText, { l: "en", s: { ...storage, deletion: "delete_on_removal" } })));
  assert.ok(!knownStorage.includes("<details"));
  const population = renderToStaticMarkup(createElement("div", null, createElement(PopulationNote, { l: "en", code: "odd_population" })));
  assert.ok(population.includes("<p>Counted population: Unknown</p><details"));
  closedRef(population, "odd_population");
  const sample = renderToStaticMarkup(createElement("div", null, createElement(PopulationNote, { l: "en", code: "registered_sample_artifacts" })));
  assert.ok(!sample.includes("<details"));
  const decision = renderToStaticMarkup(createElement(DecisionSub, { l: "en", decision: "odd_decision", needed: true }));
  assert.ok(decision.startsWith('<div class="live-sub p04-small-text">'));
  closedRef(decision, "odd_decision");
  assert.ok(!renderToStaticMarkup(createElement(DecisionSub, { l: "en", decision: "not_connected", needed: true })).includes("<details"));
  assert.equal(renderToStaticMarkup(createElement(DecisionSub, { l: "en", decision: "", needed: false })), "");
});

test("change kinds are known only for the documented words", () => {
  assert.equal(p02.changeKnown("install"), true);
  assert.equal(p02.changeKnown("odd_change"), false);
  assert.equal(p02.change("en", "odd_change", "1.0"), "Unknown");
});
