import type { Locale } from "../shared/types";
import type { Session } from "../service/api";
import { c } from "../service/copy";

export function SessionIdentity({ l, session }: { l: Locale; session: Session }) {
  return (
    <div className="planning-menu-identity">
      <p><span className="planning-menu-identity-label">{c.workspace(l)}</span> <bdi dir="ltr">{session.workspace}</bdi></p>
      <p className="planning-menu-identity-user" title={session.user}><bdi dir="ltr">{session.user}</bdi></p>
    </div>
  );
}

export default function SessionCluster({ l, session, onSignOut, compact = false }: { l: Locale; session: Session; onSignOut: () => void; compact?: boolean }) {
  return (
    <div className={compact ? "service-session header-session header-session-compact" : "service-session header-session"}>
      {!compact && <>
      <span className="service-session-item">
        <span className="service-session-label">{c.workspace(l)}</span> <bdi dir="ltr" title={session.workspace}>{session.workspace}</bdi>
      </span>
      <span className="service-session-item service-session-user" title={session.user}>
        <bdi dir="ltr">{session.user}</bdi>
      </span>
      </>}
      <button type="button" className="header-control service-signout" onClick={onSignOut}>
        {c.signOut(l)}
      </button>
    </div>
  );
}
