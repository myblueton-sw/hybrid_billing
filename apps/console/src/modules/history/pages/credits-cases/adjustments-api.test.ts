import { test } from "node:test";
import assert from "node:assert/strict";
import { chargeBlock, detailOf, latestRead, readPage } from "./adjustments-api";
const hash = "a".repeat(64);
const row = {
  id: "draft",
  period: "2026-11",
  state: "submitted",
  customer: "cust",
  contract: "contract",
  candidate: "charge",
  candidate_digest: hash,
  flags: [],
  resolution: "",
  subject: hash,
  digest: hash,
  opener: "owner",
  revision: 2,
  source: "9007199254740993.25",
  adjustment: "-0.01",
  total: "9007199254740993.24",
  currency: "USD",
  lines: [{ id: "line", amount: "1", adjusted: "0.99" }],
  entries: [],
  differences: [],
  history: [],
  check: { final: "9007199254740993.24", tax_amount: "0", tax: hash, allocation: hash },
};
test("B11 binds detail to contract, evidence and exact amounts", () => {
  const parse = (adjustment: unknown) => detailOf({ adjustment, partial: false }, "draft", row.period, row.contract);
  assert.equal(parse(row).total, row.total);
  for (const change of [
    { contract: "other" },
    { period: "2026-12" },
    { subject: "" },
    { total: 1 },
    { check: null },
    { id: "other" },
    { request: "retire" },
  ])
    assert.throws(() => parse({ ...row, ...change }));
});
test("a later month supersedes slow detail and cancelled reads", async () => {
  const guard = latestRead(),
    result: string[] = [];
  let release!: () => void;
  const slow = new Promise<void>((r) => {
    release = r;
  });
  const load = async (key: string, wait: Promise<void>) => {
    const current = guard.start();
    await wait;
    if (current()) result.push(key);
  };
  const old = load("old", slow);
  await load("new", Promise.resolve());
  release();
  await old;
  const pending = load("cancelled", Promise.resolve());
  guard.cancel();
  await pending;
  assert.deepEqual(result, ["new"]);
});
test("no run differs from a refused read", async () => {
  const empty = {
    schema: 1,
    read_only: true,
    amount_basis: "rated_candidate_total",
    cost_rule: "candidate_input_cost",
    runs: [],
    next: "",
  };
  const result = await readPage({ read: async () => empty }, "", "", "", "");
  assert.equal(result.missing, true);
  await assert.rejects(
    readPage(
      {
        read: async () => {
          throw Error("denied");
        },
      },
      "",
      "",
      "",
      "",
    ),
    /denied/,
  );
});
test("closed issue item blocks changes even while the charge is held", () => {
  const item = (stage: string, state: string) => ({ stage, state, waiverPending: false });
  assert.equal(chargeBlock({ status: "held", items: [item("issue", "done")] }), "issued");
  assert.equal(chargeBlock({ status: "approved", items: [item("issue", "waived")] }), "waived");
  assert.equal(chargeBlock({ status: "approved", items: [item("approve", "done"), item("issue", "open")] }), "");
  assert.equal(chargeBlock(undefined), "unknown");
});
