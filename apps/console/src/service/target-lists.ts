import { validatedRead, type AdminClient, type Attempt, type Outcome } from "./admin";
import { array, boolean, choice, integer, ReadParseError, shape, text } from "./strict-read";

export type TargetListArea = "identity.users";
export type FilterTerm = { key: string; value: string };

export type FixedList = {
  id: string;
  digest: string;
  matched: number;
  excluded: number;
  basis: string;
  basis_changed: boolean;
  count_changed: boolean;
  seen: number;
  fixed_at: string;
  expires_at: string;
  filter: FilterTerm[];
};

export type TargetListSummary = {
  revision: string;
  server_time: string;
  target_list: string;
  area: string;
  filter: FilterTerm[];
  digest: string;
  basis: string;
  current_basis: string;
  basis_changed: boolean;
  fixed_revision: string;
  matched_at_fix: number;
  visible_now: number;
  excluded_visible: number;
  state: "open";
  fixed_at: string;
  expires_at: string;
};

export type ListedTarget = { id: string; login: string; state: string; excluded: boolean; excluded_reason: string };
export type TargetPage = { revision: string; target_list: string; order: "id"; rows: ListedTarget[]; next: string };

const collection = "target-lists";
const termOf = shape<FilterTerm>({ key: text, value: text });
const summaryOf = shape<TargetListSummary>({
  revision: text, server_time: text, target_list: text, area: text, filter: array(termOf), digest: text, basis: text, current_basis: text, basis_changed: boolean,
  fixed_revision: text, matched_at_fix: integer, visible_now: integer, excluded_visible: integer, state: choice("open"), fixed_at: text, expires_at: text,
});
const pageOf = shape<TargetPage>({
  revision: text, target_list: text, order: choice("id"),
  rows: array(shape<ListedTarget>({ id: text, login: text, state: text, excluded: boolean, excluded_reason: text })), next: text,
});

function count(value: string | undefined): number {
  if (value === undefined || !/^(0|[1-9][0-9]*)$/.test(value)) throw new ReadParseError();
  return Number(value);
}

function flag(value: string | undefined): boolean {
  if (value !== "true" && value !== "false") throw new ReadParseError();
  return value === "true";
}

export function fixedOf(out: Outcome, seen: number): FixedList {
  return validatedRead(() => {
    const f = out.fields;
    const filter = Object.keys(f).filter((k) => k.startsWith("filter.")).sort().map((k) => ({ key: k.slice(7), value: f[k] }));
    const id = text(f.target_list), digest = text(f.digest);
    if (!id || !/^[0-9a-f]{64}$/.test(digest)) throw new ReadParseError();
    return { id, digest, matched: count(f.matched), excluded: count(f.excluded), basis: text(f.basis), basis_changed: flag(f.basis_changed), count_changed: flag(f.count_changed), seen,
      fixed_at: text(f.fixed_at), expires_at: text(f.expires_at), filter };
  });
}

export function changedOf(list: FixedList, out: Outcome): FixedList {
  return validatedRead(() => {
    const digest = text(out.fields.digest);
    if (!/^[0-9a-f]{64}$/.test(digest) || out.fields.target_list !== list.id) throw new ReadParseError();
    return { ...list, digest, excluded: count(out.fields.excluded) };
  });
}

export function targetListClient(api: AdminClient, area: TargetListArea) {
  const path = (id: string) => "/" + collection + "/" + encodeURIComponent(id);
  return {
    async fix(values: Record<string, string>, seen: { basis: string; count: number }, expected: string, rationale: string, tried: Attempt): Promise<FixedList> {
      const body = { ...values, area, seen_basis: seen.basis, seen_count: String(seen.count) };
      return fixedOf(await api.command("target_list.fix", collection, expected, rationale, body, tried), seen.count);
    },
    async exclude(list: FixedList, ids: string[], expected: string, rationale: string, tried: Attempt): Promise<FixedList> {
      return changedOf(list, await api.command("target_list.exclude", list.id, expected, rationale, { area, digest: list.digest, ids: ids.join("\n") }, tried));
    },
    async include(list: FixedList, ids: string[], expected: string, rationale: string, tried: Attempt): Promise<FixedList> {
      return changedOf(list, await api.command("target_list.include", list.id, expected, rationale, { area, digest: list.digest, ids: ids.join("\n") }, tried));
    },
    async discard(list: { id: string }, expected: string, rationale: string, tried: Attempt): Promise<void> {
      await api.command("target_list.discard", list.id, expected, rationale, { area }, tried);
    },
    async open(): Promise<TargetListSummary[]> {
      const body = await api.read("/" + collection + "?" + new URLSearchParams({ area }).toString());
      return validatedRead(() => array(summaryOf)(body.lists));
    },
    async summary(id: string): Promise<TargetListSummary> {
      const body = await api.read(path(id) + "?" + new URLSearchParams({ area }).toString());
      return validatedRead(() => summaryOf(body));
    },
    async targets(id: string, after = "", limit = 50): Promise<TargetPage> {
      const q = new URLSearchParams({ area, limit: String(limit) });
      if (after) q.set("after", after);
      const body = await api.read(path(id) + "/targets?" + q.toString());
      return validatedRead(() => pageOf(body));
    },
  };
}
