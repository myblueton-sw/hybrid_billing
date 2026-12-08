import type { Locale } from "../../../../shared/types";
import type { Profile, ProfileVersion } from "./api";
import { basisText, rc } from "./copy";
import { readFailureOf } from "./model";
import { Code, Facts, ReadProblem, Stamp } from "./parts";

export function profileLine(l: Locale, p: ProfileVersion) {
  return rc(l, p.provisional ? "profileLine" : "profileFinal", { n: p.version });
}

function Version({ l, p }: { l: Locale; p: ProfileVersion }) {
  return (
    <Facts rows={[
      [rc(l, "profile"), profileLine(l, p)],
      [rc(l, "profileName"), <Code v={p.name} />],
      [rc(l, "scopeRule"), <Code v={p.scopeRule} />],
      [rc(l, "bases"), <>{p.bases.map((b) => <span key={b} className="rs-basis">{basisText(l, b) === b ? <Code v={b} /> : basisText(l, b)}</span>)}</>],
      [rc(l, "priceEvidence"), <Code v={p.priceEvidence} />],
      [rc(l, "splitDocuments"), p.splitDocuments ? rc(l, "yes") : rc(l, "no")],
      ...(p.proposer ? [[rc(l, "proposer"), <Code key="p" v={p.proposer} />] as [string, React.ReactNode]] : []),
      [rc(l, "decided"), p.decided ? <Stamp l={l} at={p.decided} /> : rc(l, "notDecided")],
    ]} />
  );
}

export function ProfileView({ l, profile, actions }: { l: Locale; profile: Profile; actions?: React.ReactNode }) {
  return (
    <div className="rs-profile-grid" data-pending={profile.pending ? "true" : undefined}>
      <div data-review-item="S06:recon:field:profile-active">
        <h4>{rc(l, "activeProfile")}</h4>
        {profile.active ? <Version l={l} p={profile.active} /> : <p>{rc(l, "profileNone")}</p>}
      </div>
      <div data-review-item="S06:recon:field:profile-pending">
        <h4>{rc(l, "pendingProfile")}</h4>
        {profile.pending ? <Version l={l} p={profile.pending} /> : <p>{rc(l, "noPending")}</p>}
      </div>
      {actions && <div className="rs-profile-actions">{actions}</div>}
    </div>
  );
}

export function ProfileProblem({ l, error, onRetry }: { l: Locale; error: unknown; onRetry: () => void }) {
  if (readFailureOf(error) === "permission") return <p className="rs-note" data-review-item="S06:recon:field:profile">{rc(l, "profileOutside")}</p>;
  return <ReadProblem l={l} error={error} onRetry={onRetry} />;
}
