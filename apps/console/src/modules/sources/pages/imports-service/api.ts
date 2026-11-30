import type { AdminClient } from "../../../../service/admin";
import { AdminError } from "../../../../service/admin";
import { pagingOf, type Listed } from "../../../../shared/preservation/api";

export type Subject = { provider: string; scope: string; period: string };

export type ArtifactRow = Subject & {
  id: string; document: string; revision: number; role: string; kind: string; state: string; reasons: string[]; scan: string; syntax: string; bodies: string;
  size: number; bytes: string; rows: number; unavailable: boolean; verified: boolean; uploader: string; uploader_kind: string; original: string; method: string;
  collection: string; registered: string; changed: string;
};

export type Link = { collection: string; effective: boolean; countable: boolean; stale: boolean; at: string };
export type Verification = { verifier: string; evidence: string; confirmed: number; at: string };

export type ArtifactDetail = ArtifactRow & {
  holds: string; expanded: number; sender: string; recipient: string; original_number: string; stated_totals: Record<string, string>; sums: Record<string, string>;
  extractor: string; digest: string; link: Link | null; verification: Verification | null;
};

export type Blocker = { what: string; document: string; key: string; held_by: string; currency: string; collection: string };
export type Counted = { total: number; items: string[] };

export type SubjectStatus = Subject & {
  revision: string; latest_manifest: number; differs: string; would_refuse: string; blockers: Blocker[]; blocker_total: number; staging: number; behind: Counted;
  same_bytes: Counted; blocking_off: string[]; originals_unavailable: boolean; bytes_unavailable: number;
};

export type ManifestRecord = { kind: string; document: string; key: string; amount: string; currency: string; digest: string; artifact: string; locator: string };
export type Manifest = {
  number: number; records_total: number; content: string; attribution: string; evicted: boolean; originals_unavailable: boolean; at: string; sums: Record<string, string>;
  records: ManifestRecord[];
};

export type SafeRow = { key: string; locator: string; amount: string; currency: string };
export type SafeView = { artifact: string; total: number; rows: SafeRow[] };
export type SheetRow = { key: string; locator: string };
export type Sheet = { artifact: string; original: string; method: string; rows: SheetRow[] };
export type Refused = { digest: string; size: number; format: string; reasons: string[]; at: string };
export type Refusals = { refusals: Refused[]; scanning: boolean; max_bytes: number };
export type Proposal = { proposal: string; kind: string; artifact: string; reason: string; document: string; revision: number; proposer: string; state: string; target: string };
export type ArtifactList = Listed<ArtifactRow> & { revision: string };

type Raw = Record<string, unknown>;
const bad = () => new AdminError("invalid");
const obj = (v: unknown): Raw => (v && typeof v === "object" && !Array.isArray(v) ? (v as Raw) : {});
const str = (v: unknown): string => (typeof v === "string" ? v : v === undefined || v === null ? "" : (() => { throw bad(); })());
const num = (v: unknown): number => (typeof v === "number" && Number.isSafeInteger(v) && v >= 0 ? v : v === undefined ? 0 : (() => { throw bad(); })());
const flag = (v: unknown): boolean => v === true;
const arr = (v: unknown): unknown[] => (Array.isArray(v) ? v : v === undefined || v === null ? [] : (() => { throw bad(); })());
const strs = (v: unknown): string[] => arr(v).map(str);
const texts = (v: unknown): Record<string, string> => Object.fromEntries(Object.entries(obj(v)).map(([k, x]) => [k, str(x)]));

export function artifactRowOf(v: unknown): ArtifactRow {
  const r = obj(v);
  const id = str(r.id);
  if (!id) throw bad();
  return {
    id, provider: str(r.provider), scope: str(r.scope), period: str(r.period), document: str(r.document), revision: num(r.revision), role: str(r.role), kind: str(r.kind),
    state: str(r.state), reasons: strs(r.reasons), scan: str(r.scan), syntax: str(r.syntax), bodies: str(r.bodies), size: num(r.size), bytes: str(r.bytes), rows: num(r.rows),
    unavailable: flag(r.unavailable), verified: flag(r.verified), uploader: str(r.uploader), uploader_kind: str(r.uploader_kind), original: str(r.original), method: str(r.method),
    collection: str(r.collection), registered: str(r.registered), changed: str(r.changed),
  };
}

export function artifactDetailOf(v: unknown): ArtifactDetail {
  const r = obj(v);
  const link = r.link === undefined ? null : obj(r.link);
  const verification = r.verification === undefined ? null : obj(r.verification);
  return {
    ...artifactRowOf(r), holds: str(r.holds), expanded: num(r.expanded), sender: str(r.sender), recipient: str(r.recipient), original_number: str(r.original_number),
    stated_totals: texts(r.stated_totals), sums: texts(r.sums), extractor: str(r.extractor), digest: str(r.digest),
    link: link && { collection: str(link.collection), effective: flag(link.effective), countable: flag(link.countable), stale: flag(link.stale), at: str(link.at) },
    verification: verification && { verifier: str(verification.verifier), evidence: str(verification.evidence), confirmed: num(verification.confirmed), at: str(verification.at) },
  };
}

const countedOf = (v: unknown): Counted => { const c = obj(v); return { total: num(c.total), items: strs(c.items) }; };

export function statusOf(v: unknown): SubjectStatus {
  const r = obj(v);
  const refuse = str(r.would_refuse);
  if (!refuse) throw bad();
  return {
    provider: str(r.provider), scope: str(r.scope), period: str(r.period), revision: str(r.revision), latest_manifest: num(r.latest_manifest), differs: str(r.differs),
    would_refuse: refuse, blockers: arr(r.blockers).map((x) => {
      const b = obj(x);
      return { what: str(b.what), document: str(b.document), key: str(b.key), held_by: str(b.held_by), currency: str(b.currency), collection: str(b.collection) };
    }),
    blocker_total: num(r.blocker_total), staging: num(r.staging), behind: countedOf(r.behind), same_bytes: countedOf(r.same_bytes), blocking_off: strs(r.blocking_off),
    originals_unavailable: flag(r.originals_unavailable), bytes_unavailable: num(r.bytes_unavailable),
  };
}

export function manifestOf(v: unknown): Manifest {
  const r = obj(v);
  return {
    number: num(r.number), records_total: num(r.records_total), content: str(r.content), attribution: str(r.attribution), evicted: flag(r.evicted),
    originals_unavailable: flag(r.originals_unavailable), at: str(r.at), sums: texts(r.sums),
    records: arr(r.records).map((x) => {
      const m = obj(x);
      return { kind: str(m.kind), document: str(m.document), key: str(m.key), amount: str(m.amount), currency: str(m.currency), digest: str(m.digest), artifact: str(m.artifact), locator: str(m.locator) };
    }),
  };
}

export function refusalsOf(v: unknown): Refusals {
  const r = obj(v);
  if (!Array.isArray(r.refusals)) throw bad();
  return {
    refusals: arr(r.refusals).map((x) => { const f = obj(x); return { digest: str(f.digest), size: num(f.size), format: str(f.format), reasons: strs(f.reasons), at: str(f.at) }; }),
    scanning: flag(r.scanning), max_bytes: num(r.max_bytes),
  };
}

export function proposalOf(v: unknown): Proposal {
  const p = obj(v);
  return { proposal: str(p.proposal), kind: str(p.kind), artifact: str(p.artifact), reason: str(p.reason), document: str(p.document), revision: num(p.revision), proposer: str(p.proposer), state: str(p.state), target: str(p.target) };
}

export function safeViewOf(v: unknown): SafeView {
  const r = obj(v);
  return { artifact: str(r.artifact), total: num(r.total), rows: arr(r.rows).map((x) => { const s = obj(x); return { key: str(s.key), locator: str(s.locator), amount: str(s.amount), currency: str(s.currency) }; }) };
}

export function sheetOf(v: unknown): Sheet {
  const r = obj(v);
  const rows = arr(r.rows).map((x) => {
    const s = obj(x);
    if ("amount" in s || "currency" in s) throw bad();
    return { key: str(s.key), locator: str(s.locator) };
  });
  return { artifact: str(r.artifact), original: str(r.original), method: str(r.method), rows };
}

const id = (v: string) => encodeURIComponent(v);
const subjectQuery = (s: Subject) => `provider=${id(s.provider)}&scope=${id(s.scope)}&period=${id(s.period)}`;

export function intakeReads(api: Pick<AdminClient, "read">) {
  const get = async <T>(path: string, parse: (b: Raw) => T): Promise<T> => {
    const body = await api.read("/intake/" + path);
    try {
      return parse(body);
    } catch (e) {
      throw e instanceof AdminError ? e : bad();
    }
  };
  return {
    artifacts: (subject: Subject | null, after: number, limit: number) =>
      get(`artifacts?${subject ? subjectQuery(subject) + "&" : ""}after=${after}&limit=${limit}`, (b): ArtifactList => {
        if (!Array.isArray(b.artifacts)) throw bad();
        return { page: pagingOf(b.page), rows: arr(b.artifacts).map(artifactRowOf), revision: str(b.revision) };
      }),
    artifact: (artifact: string) => get("artifacts/" + id(artifact), artifactDetailOf),
    status: (subject: Subject) => get("subjects?" + subjectQuery(subject), statusOf),
    manifest: (subject: Subject, number: number, after: number, limit: number) => get(`manifests/${number}?${subjectQuery(subject)}&after=${after}&limit=${limit}`, manifestOf),
    safeView: (artifact: string, after: number, limit: number) => get(`artifacts/${id(artifact)}/safe-view?after=${after}&limit=${limit}`, safeViewOf),
    sheet: (artifact: string) => get(`artifacts/${id(artifact)}/verification-sheet`, sheetOf),
    refusals: () => get("refusals", refusalsOf),
    proposals: () => get("proposals", (b) => ({ revision: str(b.revision), proposals: arr(b.proposals).map(proposalOf) })),
  };
}

export type IntakeReads = ReturnType<typeof intakeReads>;

export function originalPath(artifact: string): string {
  return `/api/v1/intake/artifacts/${id(artifact)}/original`;
}

export async function downloadOriginal(csrf: string, artifact: string, f: typeof fetch = fetch.bind(globalThis)): Promise<Blob> {
  let r: Response;
  try {
    r = await f(originalPath(artifact), { method: "GET", credentials: "same-origin", cache: "no-store", headers: { "X-CSRF-Token": csrf } });
  } catch {
    throw new AdminError("unavailable");
  }
  if (!r.ok) {
    const code = await r.json().then((b: unknown) => str(obj(b).code), () => "");
    const failure = r.status === 401 ? "unauthenticated" : r.status === 403 ? "denied" : r.status === 404 ? "stage" : r.status === 503 ? "busy" : "unavailable";
    throw new AdminError(failure, [], 0, "", code);
  }
  return r.blob();
}

export async function sha256Hex(file: Blob): Promise<string> {
  const sum = await crypto.subtle.digest("SHA-256", await file.arrayBuffer());
  return Array.from(new Uint8Array(sum), (b) => b.toString(16).padStart(2, "0")).join("");
}
