import type { AdminClient } from "../../service/admin";
import { AdminError } from "../../service/admin";

export type Paging = { total: number; after: number; limit: number; next: number | null };
export type BundleRow = {
  bundle_id: string; state: string; target: string; customer: string; period: string; current: boolean; retained_until: string; confirmed_at: string;
  verdict: string; rerun: string; protected: boolean; holds: number;
};
export type Broken = { role: string; artifact: string; cause: string; loss_reason: string };
export type ItemRef = { role: string; artifact: string };
export type GapRef = { gap_id: string; state: string; closed_with: string };
export type BundleDetail = BundleRow & {
  purge_reason: string; supersedes: string; correction: string; superseded_by: string; superseded_reason: string; shortened_at: string; shortened_from: string;
  shortened_by: string[]; digest: string; links_verified: boolean; counts: Record<string, number>; required_roles: string[]; open_gap_rule: string; retention_holds: string;
  hold_ids: string[]; broken: Broken[]; broken_total: number; at_risk: ItemRef[]; at_risk_total: number; bound_gaps: GapRef[]; bound_total: number;
  open_gaps: { total: number; items: string[] };
};
export type Instance = { custody: string; store: string; store_kind: string; lost: boolean; loss_reason: string; verified_until: string; verification: string };
export type ItemRow = { role: string; artifact: string; version: string; digest: string; size: number; marker: string; state: string; restricted: boolean; instances: Instance[] };
export type HoldRow = { hold_id: string; state: string; reason: string; placer: string; bundles: string[]; customer: string; period: string; release_reason: string; release_proposal: string };
export type GapRow = { gap_id: string; state: string; customer: string; period: string; role: string; reason: string; owner: string; path: string; closed_with: string };
export type ProposalRow = {
  proposal_id: string; kind: string; subject: string; reason: string; state: string; proposer: string; approver: string; rationale: string; proposed_at: string;
  shorten_until: string; shorten_items: number; closing_artifact: string;
};
export type StoreRow = { name: string; kind: string; backend: string; key_responsibility: string; verification: string; instances: number; lost: number };
export type Listed<T> = { page: Paging; rows: T[] };
export type Exposed = { total: number; complete: boolean; bundles: string[] };

type Raw = Record<string, unknown>;
const bad = () => new AdminError("invalid");
const obj = (v: unknown): Raw => (v && typeof v === "object" && !Array.isArray(v) ? (v as Raw) : {});
const str = (v: unknown): string => (typeof v === "string" ? v : v === undefined ? "" : (() => { throw bad(); })());
const num = (v: unknown): number => (typeof v === "number" && Number.isSafeInteger(v) && v >= 0 ? v : v === undefined ? 0 : (() => { throw bad(); })());
const flag = (v: unknown): boolean => v === true;
const arr = (v: unknown): unknown[] => (Array.isArray(v) ? v : v === undefined || v === null ? [] : (() => { throw bad(); })());
const strs = (v: unknown): string[] => arr(v).map(str);

export function pagingOf(v: unknown): Paging {
  const p = obj(v);
  const next = p.next === undefined ? null : num(p.next);
  return { total: num(p.total), after: num(p.after), limit: num(p.limit), next };
}

export function bundleRowOf(v: unknown): BundleRow {
  const r = obj(v);
  const id = str(r.bundle_id);
  if (!id) throw bad();
  return {
    bundle_id: id, state: str(r.state), target: str(r.target), customer: str(r.customer), period: str(r.period), current: flag(r.current), retained_until: str(r.retained_until),
    confirmed_at: str(r.confirmed_at), verdict: str(r.verdict), rerun: str(r.rerun), protected: flag(r.protected), holds: num(r.holds),
  };
}

export function bundleDetailOf(v: unknown): BundleDetail {
  const r = obj(v);
  const counts: Record<string, number> = {};
  for (const [role, n] of Object.entries(obj(r.counts))) counts[role] = num(n);
  const open = obj(r.open_gaps);
  return {
    ...bundleRowOf(r), purge_reason: str(r.purge_reason), supersedes: str(r.supersedes), correction: str(r.correction), superseded_by: str(r.superseded_by),
    superseded_reason: str(r.superseded_reason), shortened_at: str(r.shortened_at), shortened_from: str(r.shortened_from), shortened_by: strs(r.shortened_by), digest: str(r.digest),
    links_verified: flag(r.links_verified), counts, required_roles: strs(r.required_roles), open_gap_rule: str(r.open_gap_rule), retention_holds: str(r.retention_holds),
    hold_ids: strs(r.hold_ids), broken: arr(r.broken).map((x) => { const b = obj(x); return { role: str(b.role), artifact: str(b.artifact), cause: str(b.cause), loss_reason: str(b.loss_reason) }; }),
    broken_total: num(r.broken_total), at_risk: arr(r.at_risk).map((x) => { const b = obj(x); return { role: str(b.role), artifact: str(b.artifact) }; }), at_risk_total: num(r.at_risk_total),
    bound_gaps: arr(r.bound_gaps).map((x) => { const g = obj(x); return { gap_id: str(g.gap_id), state: str(g.state), closed_with: str(g.closed_with) }; }), bound_total: num(r.bound_total),
    open_gaps: { total: num(open.total), items: strs(open.items) },
  };
}

function instanceOf(v: unknown): Instance {
  const r = obj(v);
  return { custody: str(r.custody), store: str(r.store), store_kind: str(r.store_kind), lost: flag(r.lost), loss_reason: str(r.loss_reason), verified_until: str(r.verified_until), verification: str(r.verification) };
}

export function itemRowOf(v: unknown): ItemRow {
  const r = obj(v);
  return { role: str(r.role), artifact: str(r.artifact), version: str(r.version), digest: str(r.digest), size: num(r.size), marker: str(r.marker), state: str(r.state), restricted: flag(r.restricted), instances: arr(r.instances).map(instanceOf) };
}

export function holdRowOf(v: unknown): HoldRow {
  const r = obj(v);
  return { hold_id: str(r.hold_id), state: str(r.state), reason: str(r.reason), placer: str(r.placer), bundles: strs(r.bundles), customer: str(r.customer), period: str(r.period), release_reason: str(r.release_reason), release_proposal: str(r.release_proposal) };
}

export function gapRowOf(v: unknown): GapRow {
  const r = obj(v);
  return { gap_id: str(r.gap_id), state: str(r.state), customer: str(r.customer), period: str(r.period), role: str(r.role), reason: str(r.reason), owner: str(r.owner), path: str(r.path), closed_with: str(r.closed_with) };
}

export function proposalRowOf(v: unknown): ProposalRow {
  const r = obj(v);
  return {
    proposal_id: str(r.proposal_id), kind: str(r.kind), subject: str(r.subject), reason: str(r.reason), state: str(r.state), proposer: str(r.proposer), approver: str(r.approver),
    rationale: str(r.rationale), proposed_at: str(r.proposed_at), shorten_until: str(r.shorten_until), shorten_items: num(r.shorten_items), closing_artifact: str(r.closing_artifact),
  };
}

export function storeRowOf(v: unknown): StoreRow {
  const r = obj(v);
  return { name: str(r.name), kind: str(r.kind), backend: str(r.backend), key_responsibility: str(r.key_responsibility), verification: str(r.verification), instances: num(r.instances), lost: num(r.lost) };
}

function listedOf<T>(body: Raw, key: string, row: (v: unknown) => T): Listed<T> {
  if (!Array.isArray(body[key])) throw bad();
  return { page: pagingOf(body.page), rows: arr(body[key]).map(row) };
}

const pageQuery = (after: number, limit: number) => `?after=${after}&limit=${limit}`;
const id = (v: string) => encodeURIComponent(v);

export function preservationReads(api: Pick<AdminClient, "read">) {
  const get = async <T>(path: string, parse: (b: Raw) => T): Promise<T> => {
    const body = await api.read("/preservation/" + path);
    try {
      return parse(body);
    } catch (e) {
      throw e instanceof AdminError ? e : bad();
    }
  };
  return {
    bundles: (after: number, limit: number) => get("bundles" + pageQuery(after, limit), (b) => listedOf(b, "bundles", bundleRowOf)),
    bundle: (bundle: string) => get("bundles/" + id(bundle), bundleDetailOf),
    items: (bundle: string, after: number, limit: number) => get(`bundles/${id(bundle)}/items` + pageQuery(after, limit), (b) => listedOf(b, "items", itemRowOf)),
    holds: (after: number, limit: number) => get("holds" + pageQuery(after, limit), (b) => listedOf(b, "holds", holdRowOf)),
    gaps: (after: number, limit: number) => get("gaps" + pageQuery(after, limit), (b) => listedOf(b, "gaps", gapRowOf)),
    proposals: (after: number, limit: number) => get("proposals" + pageQuery(after, limit), (b) => listedOf(b, "proposals", proposalRowOf)),
    exposed: () => get("exposed", (b): Exposed => ({ total: num(b.total), complete: flag(b.complete), bundles: strs(b.bundles) })),
    stores: () => get("stores", (b) => ({ stores: arr(b.stores).map(storeRowOf), remote_assurance: str(b.remote_assurance) })),
  };
}

export type PreservationReads = ReturnType<typeof preservationReads>;

export function downloadPath(bundle: string, role: string, artifact: string): string {
  return `/api/v1/preservation/bundles/${id(bundle)}/items/${id(artifact)}/download?role=${id(role)}`;
}

export type Downloaded = { blob: Blob; digest: string };

export async function downloadItem(csrf: string, bundle: string, role: string, artifact: string, f: typeof fetch = fetch.bind(globalThis)): Promise<Downloaded> {
  let r: Response;
  try {
    r = await f(downloadPath(bundle, role, artifact), { method: "GET", credentials: "same-origin", cache: "no-store", headers: { "X-CSRF-Token": csrf } });
  } catch {
    throw new AdminError("unavailable");
  }
  if (!r.ok) {
    const code = await r.json().then((b: unknown) => str(obj(b).code), () => "");
    const failure = r.status === 401 ? "unauthenticated" : r.status === 403 ? "denied" : r.status === 404 ? "stage" : r.status === 422 ? "refused" : r.status === 429 ? "limited" : "unavailable";
    throw new AdminError(failure, [], 0, "", code);
  }
  return { blob: await r.blob(), digest: r.headers.get("X-Evidence-Digest") ?? "" };
}
