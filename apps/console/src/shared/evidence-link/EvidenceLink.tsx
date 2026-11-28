import type { Locale } from "../types";
import { pick } from "../state-view/copy";
import { kinds, words } from "./copy";

export type EvidenceKind = keyof typeof kinds;

type Base = { reference: string; label: string; view: "allowed" | "denied" };

export type Evidence = Readonly<
  | (Base & { kind: "original"; originalExport: "allowed" | "denied" | "retention-blocked" })
  | (Base & { kind: Exclude<EvidenceKind, "original">; originalExport?: never })
>;

export function EvidenceLink({ l, evidence, onView, onDownload, busy = false }: { l: Locale; evidence: Evidence; onView: () => void; onDownload?: () => void; busy?: boolean }) {
  const { reference, label, kind, view } = evidence;
  const exportState = evidence.kind === "original" ? evidence.originalExport : null;
  const exportable = exportState === "allowed" && !!onDownload;
  const exportRefused = exportState === "denied" || exportState === "retention-blocked";
  return (
    <div className="evidence-link" data-kind={kind}>
      <p className="evidence-link-title"><bdi>{label}</bdi></p>
      <dl className="evidence-link-facts">
        <div><dt>{pick(l, words.kind)}</dt><dd>{pick(l, kinds[kind])}</dd></div>
        <div><dt>{pick(l, words.reference)}</dt><dd><bdi dir="ltr" className="live-mono">{reference}</bdi></dd></div>
      </dl>
      <div className="evidence-link-actions">
        {view === "allowed" ? (
          <button type="button" className="live-secondary" disabled={busy} onClick={onView}>{pick(l, words.view)}</button>
        ) : (
          <p className="evidence-link-denied">{pick(l, words.viewDenied)}</p>
        )}
        {exportable && <button type="button" className="live-secondary" disabled={busy} onClick={onDownload}>{pick(l, words.download)}</button>}
      </div>
      {exportable && <p className="evidence-link-note">{pick(l, words.downloadNote)}</p>}
      {exportRefused && <p className="evidence-link-denied">{pick(l, words.exportBlocked)}</p>}
    </div>
  );
}
