import { test } from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { renderToStaticMarkup } from "react-dom/server";
import { validOverview, type OverviewData } from "./api";
import {
  ProviderLabel,
  ProviderNamesScope,
  providerName,
  providerNames,
  providerOptionText,
} from "./provider-label";
import AccountScope from "../../calculation/pages/billing-runs/AccountScope";
import FieldsTable from "../pages/collected-source-data/FieldsTable";
import { PermittedOptions } from "../../../shared/PermittedOptions";

type Captured = { cases: { query: string; body: OverviewData }[] };
const captured: Captured = JSON.parse(
  readFileSync(new URL("./native-overview.fixture.json", import.meta.url), "utf8"),
);
const { query, body } = captured.cases[0];
const named = (names: unknown): OverviewData => {
  const copy: Record<string, unknown> = structuredClone(body);
  if (names === undefined) delete copy.provider_names;
  else copy.provider_names = names;
  return copy as unknown as OverviewData;
};
const aws = [{ provider: "sample-provider-01", name: "AWS" }];

test("the overview parser never refuses an overview for its provider names and drops unusable ones", () => {
  const q = new URLSearchParams(query);
  const astral = "\u{1F600}".repeat(128);
  for (const names of [undefined, [], aws, "AWS", null, [{ provider: "sample-provider-01" }], Array(129).fill(aws[0])])
    assert.equal(validOverview(named(names), q), true, JSON.stringify(names));
  for (const bad of [
    [...aws, { provider: "sample-provider-01", name: "Amazon" }],
    [{ provider: "sample-provider-09", name: "AWS" }],
    [{ provider: "sample-provider-01", name: "" }],
    [{ provider: "sample-provider-01", name: "   " }],
    [{ provider: "sample-provider-01", name: "\uFEFF" }],
    [{ provider: "sample-provider-01", name: "x".repeat(129) }],
    [{ provider: "sample-provider-01", name: "\u{1F600}".repeat(129) }],
    [{ provider: "sample-provider-01" }],
    [null, 7],
    "AWS",
    null,
  ])
    assert.deepEqual(providerNames(named(bad)), {}, JSON.stringify(bad));
  assert.equal(astral.length, 256);
  assert.deepEqual(providerNames(named([{ provider: "sample-provider-01", name: astral }])), { "sample-provider-01": astral });
  assert.deepEqual(providerNames(named([{ provider: "sample-provider-09", name: "X" }, ...aws])), { "sample-provider-01": "AWS" });
});

test("a provider name is looked up by its id and the id stays in option text", () => {
  const data = named(aws);
  assert.equal(providerName(data, "sample-provider-01"), "AWS");
  assert.equal(providerName(data, "sample-provider-02"), undefined);
  assert.equal(providerName(named(undefined), "sample-provider-01"), undefined);
  const names = providerNames(data);
  assert.equal(providerOptionText(names, "sample-provider-01"), "AWS (sample-provider-01)");
  assert.equal(providerOptionText(names, "sample-provider-02"), "sample-provider-02");
  assert.deepEqual(providerNames(undefined), {});
});

test("the label shows the name with the id muted and isolated, or the id alone", () => {
  const names = providerNames(named(aws));
  const shown = renderToStaticMarkup(<ProviderLabel id="sample-provider-01" names={names} />);
  assert.ok(shown.includes("<bdi>AWS</bdi>"));
  assert.ok(shown.includes('<span class="muted"><bdi dir="ltr">sample-provider-01</bdi></span>'));
  assert.equal(renderToStaticMarkup(<ProviderLabel id="sample-provider-02" names={names} />), "sample-provider-02");
  assert.equal(
    renderToStaticMarkup(<ProviderLabel id="sample-provider-02" names={names} isolate />),
    '<bdi dir="ltr">sample-provider-02</bdi>',
  );
  const scoped = renderToStaticMarkup(
    <ProviderNamesScope names={names}>
      <ProviderLabel id="sample-provider-01" isolate />
    </ProviderNamesScope>,
  );
  assert.ok(scoped.includes("<bdi>AWS</bdi>"));
  const options = renderToStaticMarkup(
    <PermittedOptions l="en" current="" listed={["sample-provider-01"]} label={(v) => providerOptionText(names, v)} />,
  );
  assert.equal(options, '<option value="sample-provider-01">AWS (sample-provider-01)</option>');
});

test("B08 account scope and the S04 field table render the provider name", () => {
  const data = named(aws);
  for (const locale of ["en", "ko", "ar"] as const) {
    const scope = renderToStaticMarkup(<AccountScope locale={locale} data={data} select={() => {}} page={() => {}} />);
    assert.ok(scope.includes("<bdi>AWS</bdi>"), locale);
    assert.ok(scope.includes('<bdi dir="ltr">sample-provider-01</bdi>'), locale);
  }
  const table = renderToStaticMarkup(
    <FieldsTable
      l="en"
      rows={data.rows}
      versions={data.versions}
      names={providerNames(data)}
      rowLabel={() => "row"}
      onInspect={() => {}}
    />,
  );
  assert.equal(table.split("<bdi>AWS</bdi>").length - 1, data.rows.length);
  const plain = renderToStaticMarkup(
    <AccountScope locale="en" data={named(undefined)} select={() => {}} page={() => {}} />,
  );
  assert.ok(!plain.includes("<bdi>AWS</bdi>"));
  assert.ok(plain.includes('<bdi dir="ltr">sample-provider-01</bdi>'));
});
