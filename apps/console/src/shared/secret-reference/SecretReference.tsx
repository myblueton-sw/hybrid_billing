import type { Locale } from "../types";
import { pick } from "../state-view/copy";
import { words } from "./copy";

export type SecretRef = Readonly<{ reference: string; owner: string; expiresAt: string | null; expired: boolean }>;

const shownTime = (l: Locale, iso: string) => {
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return iso;
  const tag = l === "ko" ? "ko-KR" : l === "ar" ? "ar-u-nu-latn" : "en-US";
  return new Intl.DateTimeFormat(tag, { dateStyle: "medium", timeStyle: "short", timeZone: "UTC" }).format(d);
};

export function SecretReference({ l, value, onRotate, onReplace, busy = false }: { l: Locale; value: SecretRef; onRotate?: () => void; onReplace?: () => void; busy?: boolean }) {
  const { reference, owner, expiresAt, expired } = value;
  return (
    <div className="secret-reference" data-expired={expired || undefined}>
      <dl className="secret-reference-facts">
        <div><dt>{pick(l, words.reference)}</dt><dd><bdi dir="ltr" className="live-mono">{reference || pick(l, words.missing)}</bdi></dd></div>
        <div><dt>{pick(l, words.owner)}</dt><dd><bdi>{owner || pick(l, words.missing)}</bdi></dd></div>
        <div><dt>{pick(l, words.expires)}</dt><dd>{expiresAt ? <bdi dir="ltr">{shownTime(l, expiresAt)}</bdi> : pick(l, words.noExpiry)}{expired && <> · <strong>{pick(l, words.expired)}</strong></>}</dd></div>
      </dl>
      <p className="secret-reference-note">{pick(l, words.never)}</p>
      {(onRotate || onReplace) && (
        <div className="secret-reference-actions">
          {onRotate && <button type="button" className="live-secondary" disabled={busy} onClick={onRotate}>{pick(l, words.rotate)}</button>}
          {onReplace && <button type="button" className="live-secondary" disabled={busy} onClick={onReplace}>{pick(l, words.replace)}</button>}
        </div>
      )}
    </div>
  );
}
