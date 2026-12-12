import type { Locale } from "../shared/types";
import { local } from "../planning/copy";
import { byScreenId } from "../planning/registry";
import { planningUrl } from "../planning/routing";
import { screenLabel } from "./service-ia";
import { interimCopy, type InterimEntry } from "./interim-panels";

export function NotYetAvailable({ l }: { l: Locale }) {
  return <span className="interim-suffix">{local(l, interimCopy.suffix)}</span>;
}

export default function InterimPanel({ l, entry, query }: { l: Locale; entry: InterimEntry; query: URLSearchParams }) {
  const target = byScreenId(entry.meanwhile);
  return (
    <section
      className="interim-panel"
      data-layout="containers"
      data-step={entry.step}
      data-interim={entry.screen + (entry.tab ? ":" + entry.tab : "")}
      role="status"
    >
      <h2>{local(l, interimCopy.title)}</h2>
      <p>{local(l, entry.purpose)}</p>
      {target && (
        <p>
          {local(l, interimCopy.meanwhile)}{" "}
          <a href={planningUrl(target.path, query, entry.meanwhileView ? { view: entry.meanwhileView } : {})}>
            {local(l, screenLabel(target.id))}
          </a>
          {local(l, interimCopy.end)}
        </p>
      )}
    </section>
  );
}
