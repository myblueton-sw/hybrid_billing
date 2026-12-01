import type { ReactNode } from "react";
import type { Locale } from "../../../../shared/types";
import { AdminError } from "../../../../service/admin";
import { Mono } from "../../../../shared/preservation/parts";
import type { Subject, Verdict } from "./api";
import { nc } from "./copy";
import { closeStageCodes, refusalKey, runStageCodes } from "./model";

export const runTarget = (id: string) => "normalization-run:" + id;
export const normalizeTarget = "normalization";
export const rolesTarget = "source-roles";

export function CodeList({ l, codes }: { l: Locale; codes: readonly string[] }) {
  if (codes.length === 0) return <>{nc.none(l)}</>;
  return <ul className="nz-codes">{codes.map((c) => <li key={c}>{nc.reason(l, c)} <Mono v={c} /></li>)}</ul>;
}

export function describeFor(l: Locale, command: string): (err: unknown) => ReactNode {
  return (err) => {
    if (!(err instanceof AdminError)) return "";
    const key = refusalKey(command, err);
    if (key === "run_stage") return <><p>{nc.refusal(l, key)}</p><CodeList l={l} codes={runStageCodes} /></>;
    if (key === "close_stage") return <><p>{nc.refusal(l, key)}</p><CodeList l={l} codes={closeStageCodes} /></>;
    return key ? nc.refusal(l, key) : "";
  };
}

export function SubjectLine({ s }: { s: Subject }) {
  return <bdi dir="ltr" className="pv-pair-values"><Mono v={s.provider} /> · <Mono v={s.scope} /> · <Mono v={s.period} /></bdi>;
}

export function VerdictLine({ l, label, v }: { l: Locale; label: string; v: Verdict | null }) {
  return (
    <div className="pv-span">
      <dt>{label}</dt>
      <dd>
        <span className={v && (v.result === "conformant" || v.result === "ready") ? undefined : "live-strong"}>{nc.verdict(l, v?.result ?? "")}</span>
        {v && v.reasons.length > 0 && <CodeList l={l} codes={v.reasons} />}
      </dd>
    </div>
  );
}

export function SplitCounts({ l, normal, errors, quarantined }: { l: Locale; normal: number; errors: number; quarantined: number }) {
  const parts: [number, string][] = [[normal, nc.normalLabel(l)], [errors, nc.errorLabel(l)], [quarantined, nc.quarantinedLabel(l)]];
  return <>{parts.map(([n, label], i) => <span key={i} className="nz-count">{i > 0 && " · "}{l === "en" ? <><bdi dir="ltr">{n}</bdi> {label}</> : <>{label} <bdi dir="ltr">{n}</bdi></>}</span>)}</>;
}
