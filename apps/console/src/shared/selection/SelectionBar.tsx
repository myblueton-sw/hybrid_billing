import { useState } from "react";
import type { Locale } from "../types";
import type { FilterTerm } from "../../service/target-lists";
import { counted } from "../plural";
import { pick } from "../state-view/copy";
import { counts, notices, words } from "./copy";
import type { SelectionView } from "./selection-model";

const fill = (text: string, values: Record<string, string>) => text.replace(/\{(\w+)\}/g, (_, k: string) => values[k] ?? "");

export type SelectionBarProps = {
  l: Locale;
  view: SelectionView;
  visible: number;
  matching: number | null;
  busy: "" | "fixing" | "discarding";
  refused: boolean;
  term: (t: FilterTerm) => string;
  time: (stamp: string) => string;
  onTickPage: (on: boolean) => void;
  onClear: () => void;
  onFix: () => void;
  onConfirm: () => void;
  onReview: () => void;
  onDiscard: () => void;
  onDiscardAndFix: () => void;
};

export function SelectionBar(p: SelectionBarProps) {
  const { l, view } = p;
  const [asking, setAsking] = useState(false);
  const tag = l === "ko" ? "ko-KR" : l === "ar" ? "ar-u-nu-latn" : "en-US";
  const n = (v: number) => new Intl.NumberFormat(tag).format(v);
  const say = (w: readonly [string, string, string], values: Record<string, string> = {}) => fill(pick(l, w), values);
  const ticked = view.onPage + view.hidden;
  const plural = (forms: (typeof counts)[keyof typeof counts], v: number, slots: Record<string, string> = {}) => counted(l, v, forms, { ...slots, n: n(v) });
  const offerFix = p.matching !== null && p.matching > 0;
  const showAsk = asking && offerFix && ticked > 0;
  const fix = () => {
    if (ticked > 0 && !showAsk) {
      setAsking(true);
      return;
    }
    setAsking(false);
    p.onFix();
  };
  const fixed = view.fixed;
  return (
    <section className="selection-bar" aria-label={say(words.selection)} data-mode={fixed ? "fixed" : "page"}>
      {view.notice && <p className="selection-notice" role="status">{say(notices[view.notice])}</p>}
      {fixed ? (
        <div className="selection-fixed">
          <h3>{say(words.fixedList)}</h3>
          <p role="status">{plural(counts.fixedCount, fixed.list.matched, { at: p.time(fixed.list.fixed_at) })}</p>
          {fixed.list.excluded > 0 && <p>{say(words.excluded, { n: n(fixed.list.excluded) })}</p>}
          <div className="selection-filters">
            <span>{say(words.fixedFilters)}</span>
            {fixed.list.filter.length === 0 ? <span>{say(words.noFilters)}</span> : (
              <ul>{fixed.list.filter.map((t) => <li key={t.key}>{p.term(t)}</li>)}</ul>
            )}
          </div>
          {fixed.keepsOwnFilter && <p className="selection-muted">{say(words.keepsOwnFilter)}</p>}
          {fixed.list.basis_changed && <p className="selection-muted">{say(words.basisChanged)}</p>}
          <p className="selection-muted">{say(words.expires, { at: p.time(fixed.list.expires_at) })}</p>
          {fixed.awaitsConfirm && (
            <div className="selection-confirm" role="alert">
              <p>{say(words.countChanged, { n: n(fixed.list.matched), seen: n(fixed.list.seen) })}</p>
              <button type="button" className="live-primary" onClick={p.onConfirm} disabled={p.busy !== ""}>{plural(counts.confirmCount, fixed.list.matched)}</button>
            </div>
          )}
          <div className="selection-actions">
            <button type="button" className="live-primary" onClick={p.onReview} disabled={!fixed.usable || p.busy !== ""}>{say(words.review)}</button>
            <button type="button" className="live-secondary" onClick={p.onDiscard} disabled={p.busy !== ""}>{say(words.discard)}</button>
            {fixed.keepsOwnFilter && <button type="button" className="service-button-link" onClick={p.onDiscardAndFix} disabled={p.busy !== ""}>{say(words.discardAndFix)}</button>}
          </div>
        </div>
      ) : (
        <div className="selection-page">
          <p role="status">{ticked === 0 ? say(words.noneTicked) : say(words.onPage, { n: n(view.onPage) })}</p>
          {view.hidden > 0 && <p className="selection-muted">{say(words.hidden, { n: n(view.hidden) })}</p>}
          <div className="selection-actions">
            <button type="button" className="live-secondary" onClick={() => p.onTickPage(true)} disabled={!view.canTickPage || p.busy !== ""}>{say(words.tickPage, { n: n(p.visible) })}</button>
            {ticked > 0 && <button type="button" className="service-button-link" onClick={p.onClear}>{say(words.clearTicks)}</button>}
            {offerFix && (
              <button type="button" className="live-primary" onClick={fix} disabled={p.busy !== ""} aria-busy={p.busy === "fixing"}>
                {p.busy === "fixing" ? say(words.fixing) : view.notice === "expired" ? say(words.fixAgain, { n: n(p.matching ?? 0) }) : say(words.fixMatching, { n: n(p.matching ?? 0) })}
              </button>
            )}
          </div>
          {showAsk && (
            <div className="selection-confirm" role="alert">
              <p>{plural(counts.fixAsks, ticked)}</p>
              <button type="button" className="live-primary" onClick={fix} disabled={p.busy !== ""}>{say(words.fixMatching, { n: n(p.matching ?? 0) })}</button>
              <button type="button" className="service-button-link" onClick={() => setAsking(false)}>{say(words.keepTicks)}</button>
            </div>
          )}
        </div>
      )}
      {p.refused && <p className="selection-problem" role="alert">{say(words.refused)}</p>}
    </section>
  );
}
