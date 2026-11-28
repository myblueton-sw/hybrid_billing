import type { Locale } from "../types";
import { pick } from "../state-view/copy";
import { actors, words } from "./copy";

export type ActorType = keyof typeof actors;

export type TimelineEvent = Readonly<{
  id: string;
  title: string;
  occurredAt: string;
  receivedAt: string;
  actorType: ActorType;
  actor: string;
  revision: string;
  reason: string;
}>;

const tag = (l: Locale) => (l === "ko" ? "ko-KR" : l === "ar" ? "ar-u-nu-latn" : "en-US");

function time(l: Locale, iso: string): string | null {
  const d = new Date(iso);
  if (!iso || Number.isNaN(d.getTime())) return null;
  return new Intl.DateTimeFormat(tag(l), { dateStyle: "medium", timeStyle: "medium", timeZone: "UTC" }).format(d);
}

export function receivedLate(e: TimelineEvent): boolean {
  const a = new Date(e.occurredAt).getTime(), b = new Date(e.receivedAt).getTime();
  return !Number.isNaN(a) && !Number.isNaN(b) && b > a;
}

export function Timeline({ l, events, label, level = 3 }: { l: Locale; events: readonly TimelineEvent[]; label?: string; level?: 3 | 4 | 5 }) {
  const Heading = `h${level}` as const;
  const missing = pick(l, words.missing);
  const at = (iso: string) => { const t = time(l, iso); return t ? <bdi dir="ltr">{t}</bdi> : missing; };
  if (events.length === 0) return <p className="timeline-empty">{pick(l, words.empty)}</p>;
  return (
    <section className="timeline" aria-label={label ?? pick(l, words.heading)}>
      <p className="timeline-order">{pick(l, words.order)}</p>
      <ol className="timeline-events">
        {events.map((e) => (
          <li key={e.id} className="timeline-event" data-actor={e.actorType}>
            <Heading className="timeline-title">{e.title}</Heading>
            <dl className="timeline-facts">
              <div><dt>{pick(l, words.occurred)}</dt><dd>{at(e.occurredAt)}</dd></div>
              <div><dt>{pick(l, words.received)}</dt><dd>{at(e.receivedAt)}{receivedLate(e) && <span className="timeline-late"> · {pick(l, words.late)}</span>}</dd></div>
              <div><dt>{pick(l, words.actor)}</dt><dd>{pick(l, actors[e.actorType] ?? actors.unknown)}{e.actor && <> · <bdi>{e.actor}</bdi></>}</dd></div>
              <div><dt>{pick(l, words.revision)}</dt><dd>{e.revision ? <bdi dir="ltr" className="live-mono">{e.revision}</bdi> : missing}</dd></div>
              <div><dt>{pick(l, words.reason)}</dt><dd>{e.reason ? <bdi>{e.reason}</bdi> : missing}</dd></div>
            </dl>
          </li>
        ))}
      </ol>
    </section>
  );
}
