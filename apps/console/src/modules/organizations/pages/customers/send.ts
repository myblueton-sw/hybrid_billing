import { useRef, useState } from "react";
import type { Locale } from "../../../../shared/types";
import { AdminError, attempt, type AdminClient, type Attempt, type CommandId, type Outcome as Result } from "../../../../service/admin";
import { c as sc, retryPhrase } from "../../../../service/copy";
import { keepsAttempt, react } from "../changes/live-model";
import { attemptKey, outcomeOf, type FormKind, type Outcome } from "./model";

type Kept = { tried: Attempt; expected: string; key: string };
export type Sent = { ok: true; out: Result } | { ok: false; outcome: Outcome };

export function failureOutcome(l: Locale, form: FormKind, e: unknown): Outcome {
  const failure = e instanceof AdminError ? e.failure : "failed";
  const fields = e instanceof AdminError ? e.fields : [];
  const operation = e instanceof AdminError ? e.operation : "";
  const retryText = failure === "limited"
    ? sc.limited(l, retryPhrase(l, e instanceof AdminError && e.retryAfter ? e.retryAfter : 60))
    : failure === "reauth" || failure === "reauth_cancelled" ? sc.reauthText(l, failure) : "";
  return outcomeOf(l, form, failure, fields, operation, retryText);
}

export function nextAttempt(kept: Kept | undefined, key: string, expected: string, fresh: () => Attempt = attempt): Kept {
  return kept && kept.key === key ? kept : { tried: fresh(), expected, key };
}

export function useSend(api: AdminClient, l: Locale, revision: () => string) {
  const kept = useRef<Partial<Record<FormKind, Kept>>>({});
  const [busy, setBusy] = useState<FormKind | null>(null);
  const send = async (form: FormKind, id: CommandId, target: string, reason: string, values: Record<string, string>): Promise<Sent | null> => {
    if (busy) return null;
    const a = nextAttempt(kept.current[form], attemptKey(id, target, reason, values), revision());
    kept.current[form] = a;
    setBusy(form);
    try {
      const out = await api.command(id, target, a.expected, reason, values, a.tried);
      kept.current[form] = undefined;
      return { ok: true, out };
    } catch (e) {
      const failure = e instanceof AdminError ? e.failure : "failed";
      if (!keepsAttempt(react("propose", failure, e instanceof AdminError ? e.fields : []))) kept.current[form] = undefined;
      return { ok: false, outcome: failureOutcome(l, form, e) };
    } finally {
      setBusy(null);
    }
  };
  return { busy, send };
}
