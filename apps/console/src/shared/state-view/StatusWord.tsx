import type { Locale } from "../types";
import { pick, type Words } from "./copy";

export const statusWords = {
  blocked: ["Blocked", "차단", "محظور"],
  action: ["Needs action", "조치 필요", "يلزم إجراء"],
  failed: ["Failed", "실패", "تعذّر"],
  notConnected: ["Not connected", "연결되지 않음", "غير متصل"],
  note: ["Note", "참고", "ملاحظة"],
} as const satisfies Record<string, Words>;

export type StatusKind = keyof typeof statusWords;

export function statusLead(l: Locale, kind: StatusKind) {
  return pick(l, statusWords[kind]) + ":";
}

export function StatusWord({ l, kind }: { l: Locale; kind: StatusKind }) {
  return (
    <>
      <strong className="status-word" data-status={kind}>
        {statusLead(l, kind)}
      </strong>{" "}
    </>
  );
}
