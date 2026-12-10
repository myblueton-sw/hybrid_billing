import type { Locale } from "../types";
import { facts, fill, guidance, misc, pick, sentences, titles, type Words } from "./copy";

export type JobState = "queued" | "running" | "waiting" | "succeeded" | "failed" | "cancelled";

export type Counts = { targets: number; succeeded: number; held: number; failed: number; unprocessed: number };

export type Evidence =
  | { kind: "loading"; scope?: string; stage?: string; checkedAt?: string; cancellable?: boolean }
  | { kind: "verified-zero"; value: string; basis: string }
  | { kind: "none"; object?: string }
  | { kind: "not-received"; awaited?: string; checkedAt?: string }
  | { kind: "unsupported"; limit?: string }
  | { kind: "denied"; action?: string; target?: string; outOfScope?: boolean }
  | { kind: "stale"; value?: string; asOf?: string; refresh?: string; impact?: string }
  | { kind: "blocked"; code?: string; basis?: string; owner?: string; condition?: string }
  | { kind: "outcome-unknown"; requestId?: string; lookedUp?: string }
  | { kind: "partial"; counts?: Counts }
  | { kind: "failure"; explanation?: string; requestId?: string; retrySafe?: boolean }
  | { kind: "signed-out" }
  | { kind: "session-ended" };

export type StateKind = Evidence["kind"];

export const stateKinds: readonly StateKind[] = ["loading", "verified-zero", "none", "not-received", "unsupported", "denied", "stale", "blocked", "outcome-unknown", "partial", "failure", "signed-out", "session-ended"];

export type Fact = { label: string; text: string; missing: boolean; machine: boolean; prose: boolean };

export type StateText = { title: string; sentence: string; tag: string; tagKind: "" | "confirm" | "stale" | "code"; facts: Fact[]; guidance: string; unbalanced: boolean; value: string };

export function stateSentence(e: Evidence, l: Locale): string {
  switch (e.kind) {
    case "loading":
      return e.scope ? fill(l, sentences.loadingScope, e.scope) : pick(l, sentences.loading);
    case "none":
      return e.object ? fill(l, sentences.noneObject, e.object) : pick(l, sentences.none);
    case "verified-zero":
    case "not-received":
    case "failure":
      return pick(l, sentences[e.kind]);
    default:
      return "";
  }
}

export function partialBalanced(c: Counts): boolean {
  return c.targets === c.succeeded + c.held + c.failed + c.unprocessed;
}

export function stateText(e: Evidence, l: Locale): StateText {
  const fact = (label: Words, value: string | undefined, machine = false, prose = false): Fact => ({
    label: pick(l, label),
    text: value === undefined || value === "" ? pick(l, misc.missing) : value,
    missing: value === undefined || value === "",
    machine,
    prose,
  });
  const out: StateText = { title: pick(l, titles[e.kind]), sentence: stateSentence(e, l), tag: "", tagKind: "", facts: [], guidance: pick(l, guidance[e.kind]), unbalanced: false, value: "" };
  switch (e.kind) {
    case "loading":
      out.facts = [fact(facts.scope, e.scope), fact(facts.stage, e.stage), fact(facts.checkedAt, e.checkedAt, true)];
      out.value = pick(l, misc.computing);
      break;
    case "verified-zero":
      out.facts = [fact(facts.value, e.value, true), fact(facts.basis, e.basis, false, true)];
      break;
    case "none":
      out.facts = [fact(facts.object, e.object)];
      break;
    case "not-received":
      out.facts = [fact(facts.awaited, e.awaited), fact(facts.checkedAt, e.checkedAt, true)];
      break;
    case "unsupported":
      out.facts = [fact(facts.limit, e.limit, false, true)];
      break;
    case "denied":
      out.facts = e.outOfScope ? [] : [fact(facts.action, e.action), fact(facts.target, e.target)];
      break;
    case "stale":
      out.facts = [fact(facts.asOf, e.asOf, true), fact(facts.refresh, e.refresh, false, true), fact(facts.impact, e.impact, false, true)];
      out.value = e.value ?? "";
      out.tag = pick(l, misc.staleTag);
      out.tagKind = "stale";
      break;
    case "blocked":
      out.facts = [fact(facts.basis, e.basis, false, true), fact(facts.owner, e.owner), fact(facts.condition, e.condition, false, true)];
      out.tag = e.code ?? "";
      out.tagKind = e.code ? "code" : "";
      if (!e.code) out.facts.unshift(fact(facts.code, undefined));
      break;
    case "outcome-unknown":
      out.facts = [fact(facts.requestId, e.requestId, true), fact(facts.lookedUp, e.lookedUp, true)];
      out.tag = pick(l, misc.needsConfirmation);
      out.tagKind = "confirm";
      break;
    case "partial": {
      const c = e.counts;
      const n = (v: number | undefined) => (v === undefined ? undefined : String(v));
      out.facts = [fact(facts.targets, n(c?.targets), true), fact(facts.succeeded, n(c?.succeeded), true), fact(facts.held, n(c?.held), true), fact(facts.failed, n(c?.failed), true), fact(facts.unprocessed, n(c?.unprocessed), true)];
      out.unbalanced = !!c && !partialBalanced(c);
      break;
    }
    case "failure":
      out.facts = [fact(facts.explanation, e.explanation, false, true), fact(facts.requestId, e.requestId, true), fact(facts.retry, e.retrySafe === undefined ? undefined : pick(l, e.retrySafe ? misc.retrySafe : misc.retryUnsafe))];
      break;
  }
  return out;
}
