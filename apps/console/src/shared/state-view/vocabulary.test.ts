import { test } from "node:test";
import assert from "node:assert/strict";
import { partialBalanced, stateKinds, stateSentence, stateText, type Evidence, type JobState } from "./vocabulary";
import { guidance, marks, misc, particle, sentences, titles } from "./copy";

const full: Evidence[] = [
  { kind: "loading", scope: "LE-1 2026-10", stage: "allocation", checkedAt: "2026-11-28T10:00Z", cancellable: true },
  { kind: "verified-zero", value: "0 KRW", basis: "no usage confirmed for this scope" },
  { kind: "none", object: "registered contracts" },
  { kind: "not-received", awaited: "provider export", checkedAt: "2026-11-28T09:00Z" },
  { kind: "unsupported", limit: "provider X contract Y version 3" },
  { kind: "denied", action: "approve", target: "RUN-7" },
  { kind: "stale", value: "1,200 USD", asOf: "2026-11-27T00:00Z", refresh: "read timed out", impact: "totals may be behind" },
  { kind: "blocked", code: "BLK-42", basis: "missing rate", owner: "finance", condition: "publish the rate" },
  { kind: "outcome-unknown", requestId: "ERP-991", lookedUp: "2026-11-28T08:00Z" },
  { kind: "partial", counts: { targets: 10, succeeded: 6, held: 1, failed: 2, unprocessed: 1 } },
  { kind: "failure", explanation: "read service unavailable", requestId: "req-1", retrySafe: true },
  { kind: "signed-out" },
  { kind: "session-ended" },
];

test("every state has its own title and guidance in every language, and the thirteen kinds stay distinct", () => {
  for (const l of ["en", "ko", "ar"] as const) {
    const seen = new Set<string>();
    for (const e of full) {
      const t = stateText(e, l);
      assert.ok(t.title && t.guidance, e.kind);
      seen.add(t.title);
      assert.ok(t.facts.every((f) => !f.missing), e.kind);
    }
    assert.equal(seen.size, stateKinds.length);
  }
  assert.equal(stateKinds.length, Object.keys(titles).length);
  assert.equal(Object.keys(guidance).length, stateKinds.length);
});

test("a missing piece of evidence is named as not available and never filled in", () => {
  for (const kind of stateKinds) {
    if (kind === "verified-zero") continue;
    const t = stateText({ kind } as Evidence, "en");
    for (const f of t.facts) {
      assert.equal(f.missing, true, kind + " " + f.label);
      assert.equal(f.text, misc.missing[0]);
    }
  }
});

test("every digit run in the output comes from the evidence or the fixed copy, for varied evidence", () => {
  const fixed = [titles, guidance, misc, marks, sentences].flatMap((g) => Object.values(g).flat()).join(" ");
  let seed = 20261128;
  const rand = (n: number) => ((seed = (seed * 1103515245 + 12345) % 2147483648), seed % n);
  const text = () => (rand(4) === 0 ? undefined : `V${rand(100000)}-${rand(9999)}`);
  const num = () => rand(5000);
  for (let n = 0; n < 500; n++) {
    for (const kind of stateKinds) {
      const e = {
        kind,
        scope: text(), stage: text(), checkedAt: text(), value: text() ?? "0 KRW", basis: text() ?? "basis", object: text(), awaited: text(), limit: text(),
        action: text(), target: text(), asOf: text(), refresh: text(), impact: text(), code: text(), owner: text(), condition: text(), requestId: text(),
        lookedUp: text(), explanation: text(), retrySafe: rand(3) === 0 ? undefined : rand(2) === 0,
        counts: rand(4) === 0 ? undefined : { targets: num(), succeeded: num(), held: num(), failed: num(), unprocessed: num() },
      } as unknown as Evidence;
      const given = JSON.stringify(e);
      for (const l of ["en", "ko", "ar"] as const) {
        const t = stateText(e, l);
        const out = [t.title, t.sentence, t.tag, t.value, t.guidance, ...t.facts.map((f) => f.text)].join(" ");
        for (const run of out.match(/\d+/g) ?? []) assert.ok(given.includes(run) || fixed.includes(run), `${kind} ${l} invented ${run}`);
      }
    }
  }
});

test("the digit check catches an invented number", () => {
  const given = JSON.stringify({ kind: "partial", counts: { targets: 3, succeeded: 1, held: 1, failed: 1, unprocessed: 0 } });
  const fixed = [titles, guidance, misc, marks, sentences].flatMap((g) => Object.values(g).flat()).join(" ");
  const invented = "4711";
  assert.equal(given.includes(invented) || fixed.includes(invented), false);
});

test("stale keeps its value, outcome unknown never offers reissue, and denied out of scope shows nothing", () => {
  const stale = stateText({ kind: "stale", value: "1,200 USD" }, "en");
  assert.equal(stale.value, "1,200 USD");
  assert.equal(stale.tagKind, "stale");
  for (const l of ["en", "ko", "ar"] as const) {
    const g = stateText({ kind: "outcome-unknown" }, l).guidance;
    assert.ok(g.length > 0);
  }
  assert.match(stateText({ kind: "outcome-unknown" }, "en").guidance, /Do not issue it again/);
  assert.deepEqual(stateText({ kind: "denied", action: "approve", target: "RUN-7", outOfScope: true }, "en").facts, []);
});

test("a partial count that does not add up is reported, not corrected", () => {
  assert.equal(partialBalanced({ targets: 10, succeeded: 6, held: 1, failed: 2, unprocessed: 1 }), true);
  const t = stateText({ kind: "partial", counts: { targets: 10, succeeded: 6, held: 1, failed: 1, unprocessed: 1 } }, "en");
  assert.equal(t.unbalanced, true);
  assert.equal(t.facts[0].text, "10");
  assert.equal(t.facts.reduce((s, f, i) => (i ? s + Number(f.text) : s), 0), 9);
});

type PartialIsNotAJobState = [Extract<JobState, "partial">] extends [never] ? true : false;
const partialIsNotAJobState: PartialIsNotAJobState = true;

test("job states are their own set and partial is never one of them (checked at compile time)", () => {
  assert.equal(partialIsNotAJobState, true);
});

test("the six inline value marks have six different words", () => {
  for (const l of [0, 1, 2] as const) {
    const words = [misc.verified[l], ...Object.values(marks).map((w) => w[l])];
    assert.equal(new Set(words).size, 6);
  }
});

test("empty, loading and error each have one sentence, and unknown stays distinct from empty and zero", () => {
  const kinds: Evidence[] = [{ kind: "none" }, { kind: "verified-zero", value: "0 KRW", basis: "b" }, { kind: "not-received" }, { kind: "failure" }, { kind: "loading" }];
  for (const l of ["en", "ko", "ar"] as const) {
    const said = kinds.map((e) => stateSentence(e, l));
    assert.ok(said.every((x) => x.length > 10), l);
    assert.equal(new Set(said).size, kinds.length, l);
    assert.equal(stateText({ kind: "failure" }, l).sentence, said[3]);
    assert.equal(stateSentence({ kind: "not-received" }, l).split(/[.。]/)[1], stateSentence({ kind: "failure" }, l).split(/[.。]/)[1], l);
    for (const kind of ["denied", "stale", "blocked", "partial", "unsupported", "outcome-unknown", "signed-out", "session-ended"] as const) assert.equal(stateSentence({ kind } as Evidence, l), "");
  }
  assert.match(stateSentence({ kind: "none" }, "en"), /not a zero value/);
  assert.match(stateSentence({ kind: "not-received" }, "en"), /unknown, not zero or empty/);
  assert.match(stateSentence({ kind: "failure" }, "en"), /unknown, not zero or empty/);
  assert.match(stateSentence({ kind: "verified-zero", value: "0", basis: "b" }, "en"), /this zero has been checked/);
});

test("the sentence names the given scope or object verbatim and never invents one", () => {
  assert.equal(stateSentence({ kind: "loading", scope: "LE-1 2026-10" }, "en"), "Loading LE-1 2026-10. Values appear when loading finishes.");
  assert.equal(stateSentence({ kind: "none", object: "registered contracts" }, "en"), "No registered contracts recorded yet. This is not a zero value.");
  assert.equal(stateSentence({ kind: "none", object: "a $& b" }, "en"), "No a $& b recorded yet. This is not a zero value.");
  assert.equal(stateSentence({ kind: "loading", scope: "" }, "en"), sentences.loading[0]);
  for (const l of ["en", "ko", "ar"] as const) {
    assert.ok(stateSentence({ kind: "loading", scope: "S-9" }, l).includes("S-9"));
    assert.ok(stateSentence({ kind: "none", object: "O-9" }, l).includes("O-9"));
    assert.doesNotMatch(stateSentence({ kind: "none" }, l), /\{x\}/);
  }
});

test("Korean sentences pick the particle from the final syllable and fall back to the paired form", () => {
  assert.equal(particle("계약", "이가"), "이");
  assert.equal(particle("청구서", "이가"), "가");
  assert.equal(particle("계약", "을를"), "을");
  assert.equal(particle("청구서", "을를"), "를");
  assert.equal(particle("RUN-7", "이가"), "이(가)");
  assert.equal(particle("2026-10", "을를"), "을(를)");
  assert.equal(stateSentence({ kind: "none", object: "등록된 계약" }, "ko"), "아직 기록된 등록된 계약이 없습니다. 0 값이 아닙니다.");
  assert.equal(stateSentence({ kind: "none", object: "청구서" }, "ko"), "아직 기록된 청구서가 없습니다. 0 값이 아닙니다.");
  assert.equal(stateSentence({ kind: "loading", scope: "LE-1" }, "ko"), "LE-1을(를) 불러오는 중입니다. 불러오기가 끝나면 값이 표시됩니다.");
  assert.equal(stateSentence({ kind: "loading", scope: "$& 계약" }, "ko"), "$& 계약을 불러오는 중입니다. 불러오기가 끝나면 값이 표시됩니다.");
});
