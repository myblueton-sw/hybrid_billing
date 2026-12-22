import type { AdminClient } from "../../../../service/admin";
import { AdminError } from "../../../../service/admin";
import { pagingOf, type Listed } from "../../../../shared/preservation/api";

export type Subject = { provider: string; scope: string; period: string };

export type RunRow = {
  run: string; evicted: boolean; state: string; standing: string; model: string; provider: string; source_version: string; revision: number; scope: string; period: string;
  manifest: number; rows: number; checked: number; normal: number; errors: number; quarantined: number; format: string; billing: string; opener: string; opened: string; changed: string;
  counted: boolean; superseded: boolean; print: string; evicted_at: string;
};

export type RunList = Listed<RunRow> & { revision: string; target: string; sync: { rows: number; mib: number } };
export type Verdict = { result: string; reasons: string[] };

export type RunDetail = {
  run: string; evicted: boolean; state: string; standing: string; model: string; provider: string; source_version: string; target: string; revision: number; scope: string;
  period: string; manifest: number; rows: number; checked: number; normal: number; errors: number; quarantined: number; sums: Record<string, Record<string, string>>;
  format: Verdict | null; billing: Verdict | null; findings_total: number; opened: string; changed: string;
};

export type Cell = { state: string; text: string };
export type NormalRow = { chunk: number; position: number; key: string; document: string; cells: Record<string, Cell>; lacking: string[] };
export type RowsPage = { format: Verdict | null; billing: Verdict | null; rows: NormalRow[]; after: number; limit: number };

export type Effective = { run: string; manifest: number; standing: string; usable: boolean; superseded: string; counted_conflict: boolean; replacement: { run: string; proposer: string } | null };

export type AdoptionEntry = { revision: number; state: string; proposer: string; approver: string; proposed: string; adopted: string };
export type Adoptions = { target: string; declared: number; adopted: AdoptionEntry | null; pending: AdoptionEntry | null };

export type RoleRow = { role: string; holder: string; active: boolean; granted: string; expiry: string };
export type GuidanceValue = { state: string; value: string; label: string };
export type SourceRoles = {
  connection: string; roles: RoleRow[]; reading: boolean;
  guidance: { provider: string; storage_cost: GuidanceValue; query_cost: GuidanceValue; expected_period: GuidanceValue };
};

type Raw = Record<string, unknown>;
const bad = () => new AdminError("invalid");
const obj = (v: unknown): Raw => (v && typeof v === "object" && !Array.isArray(v) ? (v as Raw) : {});
const str = (v: unknown): string => (typeof v === "string" ? v : v === undefined || v === null ? "" : (() => { throw bad(); })());
const num = (v: unknown): number => (typeof v === "number" && Number.isSafeInteger(v) && v >= 0 ? v : v === undefined || v === null ? 0 : (() => { throw bad(); })());
const flag = (v: unknown): boolean => v === true;
const arr = (v: unknown): unknown[] => (Array.isArray(v) ? v : v === undefined || v === null ? [] : (() => { throw bad(); })());
const strs = (v: unknown): string[] => arr(v).map(str);

export function verdictOf(v: unknown): Verdict | null {
  if (v === null || v === undefined) return null;
  const r = obj(v);
  return { result: str(r.result), reasons: strs(r.reasons) };
}

export function runRowOf(v: unknown): RunRow {
  const r = obj(v);
  const run = str(r.run);
  if (!run) throw bad();
  return {
    run, evicted: flag(r.evicted), state: str(r.state), standing: str(r.standing), model: str(r.model), provider: str(r.provider), source_version: str(r.source_version),
    revision: num(r.revision), scope: str(r.scope), period: str(r.period), manifest: num(r.manifest), rows: num(r.rows), checked: num(r.checked), normal: num(r.normal),
    errors: num(r.errors), quarantined: num(r.quarantined), format: str(r.format), billing: str(r.billing), opener: str(r.opener), opened: str(r.opened), changed: str(r.changed),
    counted: flag(r.counted), superseded: flag(r.superseded), print: str(r.print), evicted_at: str(r.evicted_at),
  };
}

export function runDetailOf(v: unknown): RunDetail {
  const r = obj(v);
  const run = str(r.run);
  if (!run) throw bad();
  const sums: Record<string, Record<string, string>> = {};
  for (const [field, by] of Object.entries(obj(r.sums))) sums[field] = Object.fromEntries(Object.entries(obj(by)).map(([c, x]) => [c, str(x)]));
  if (flag(r.evicted)) {
    const t = obj(r.tombstone);
    return {
      run, evicted: true, state: str(t.state), standing: t.counted === true ? "counted" : "", model: "", provider: "", source_version: "", target: "", revision: 0, scope: "", period: "",
      manifest: 0, rows: 0, checked: num(t.checked), normal: num(t.normal), errors: num(t.errors), quarantined: num(t.quarantined), sums: {},
      format: t.format ? { result: str(t.format), reasons: [] } : null, billing: t.billing ? { result: str(t.billing), reasons: [] } : null, findings_total: 0, opened: "", changed: str(t.evicted_at),
    };
  }
  return {
    run, evicted: false, state: str(r.state), standing: str(r.standing), model: str(r.model), provider: str(r.provider), source_version: str(r.source_version), target: str(r.target),
    revision: num(r.revision), scope: str(r.scope), period: str(r.period), manifest: num(r.manifest), rows: num(r.rows), checked: num(r.checked), normal: num(r.normal),
    errors: num(r.errors), quarantined: num(r.quarantined), sums, format: verdictOf(r.format), billing: verdictOf(r.billing), findings_total: num(r.findings_total),
    opened: str(r.opened), changed: str(r.changed),
  };
}

export function rowsPageOf(v: unknown): RowsPage {
  const r = obj(v);
  if (!Array.isArray(r.rows)) throw bad();
  return {
    format: verdictOf(r.format), billing: verdictOf(r.billing), after: num(r.after), limit: num(r.limit),
    rows: arr(r.rows).map((x) => {
      const row = obj(x);
      const cells: Record<string, Cell> = {};
      for (const [name, c] of Object.entries(obj(row.cells))) { const cell = obj(c); cells[name] = { state: str(cell.state), text: str(cell.text) }; }
      return { chunk: num(row.chunk), position: num(row.position), key: str(row.key), document: str(row.document), cells, lacking: strs(row.lacking) };
    }),
  };
}

export function effectiveOf(v: unknown): Effective {
  const r = obj(v);
  const rep = r.replacement === null || r.replacement === undefined ? null : obj(r.replacement);
  return {
    run: str(r.run), manifest: num(r.manifest), standing: str(r.standing), usable: flag(r.usable), superseded: str(r.superseded), counted_conflict: flag(r.counted_conflict),
    replacement: rep && { run: str(rep.run), proposer: str(rep.proposer) },
  };
}

const adoptionOf = (v: unknown): AdoptionEntry | null => {
  if (v === null || v === undefined) return null;
  const a = obj(v);
  return { revision: num(a.revision), state: str(a.state), proposer: str(a.proposer), approver: str(a.approver), proposed: str(a.proposed), adopted: str(a.adopted) };
};

export function adoptionsOf(v: unknown): Adoptions {
  const r = obj(v);
  return { target: str(r.target), declared: num(r.declared), adopted: adoptionOf(r.adopted), pending: adoptionOf(r.pending) };
}

const guidanceValueOf = (v: unknown): GuidanceValue => { const g = obj(v); return { state: str(g.state) || "unknown", value: str(g.value), label: str(g.label) }; };

export function sourceRolesOf(v: unknown): SourceRoles {
  const r = obj(v);
  if (!Array.isArray(r.roles)) throw bad();
  const g = obj(r.guidance);
  return {
    connection: str(r.connection), reading: flag(r.reading),
    roles: arr(r.roles).map((x) => { const o = obj(x); return { role: str(o.role), holder: str(o.holder), active: flag(o.active), granted: str(o.granted), expiry: str(o.expiry) }; }),
    guidance: { provider: str(g.provider), storage_cost: guidanceValueOf(g.storage_cost), query_cost: guidanceValueOf(g.query_cost), expected_period: guidanceValueOf(g.expected_period) },
  };
}

const id = (v: string) => encodeURIComponent(v);
const subjectQuery = (s: Subject) => `provider=${id(s.provider)}&scope=${id(s.scope)}&period=${id(s.period)}`;

export function normalizeReads(api: Pick<AdminClient, "read">) {
  const get = async <T>(path: string, parse: (b: Raw) => T): Promise<T> => {
    const body = await api.read("/normalization/" + path);
    try {
      return parse(body);
    } catch (e) {
      throw e instanceof AdminError ? e : bad();
    }
  };
  return {
    runs: (subject: Subject | null, after: number, limit: number) =>
      get(`runs?${subject ? subjectQuery(subject) + "&" : ""}after=${after}&limit=${limit}`, (b): RunList => {
        if (!Array.isArray(b.runs)) throw bad();
        const sync = obj(b.sync);
        return { page: pagingOf(b.page), rows: arr(b.runs).map(runRowOf), revision: str(b.revision), target: str(b.target), sync: { rows: num(sync.rows), mib: num(sync.mib) } };
      }),
    run: (run: string) => get("runs/" + id(run), runDetailOf),
    rows: (run: string, after: number, limit: number) => get(`runs/${id(run)}/rows?after=${after}&limit=${limit}`, rowsPageOf),
    effective: (subject: Subject) => get("effective?" + subjectQuery(subject), effectiveOf),
    adoptions: (provider: string, sourceVersion: string) => get(`adoptions?provider=${id(provider)}&source_version=${id(sourceVersion)}`, body => {
      const selection = adoptionsOf(body);
      if ((sourceVersion === "focus-1.5-usage") !== (selection.target === "focus-1.5-subset")) throw bad();
      return selection;
    }),
    roles: (connection: string, provider: string) => get(`source-roles?connection=${id(connection)}&provider=${id(provider)}`, sourceRolesOf),
  };
}

export type NormalizeReads = ReturnType<typeof normalizeReads>;
