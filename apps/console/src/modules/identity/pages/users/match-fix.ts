import { AdminError, attempt, type AdminClient, type Outcome, type UsersQuery } from "../../../../service/admin";
import { matchValues, type MatchCount } from "../../../../service/identity-bulk";
import { targetListClient, type FixedList } from "../../../../service/target-lists";

async function once<T>(run: () => Promise<T>): Promise<T> {
  try {
    return await run();
  } catch (e) {
    if (e instanceof AdminError && e.failure === "conflict") return run();
    throw e;
  }
}

export const leftoverAfterSeconds = 60;

export function leftover(fixedAt: string, now: string): boolean {
  const fixed = Date.parse(fixedAt);
  const at = Date.parse(now);
  return Number.isFinite(fixed) && Number.isFinite(at) && at - fixed >= leftoverAfterSeconds * 1000;
}

export async function fixThroughList(api: AdminClient, query: UsersQuery, c: MatchCount, revision: () => Promise<string>, rationale: string): Promise<Outcome> {
  const lists = targetListClient(api, "identity.users");
  const fix = (tried = attempt()) => once(async () => lists.fix(matchValues(query), { basis: c.list_version, count: c.count }, await revision(), rationale, tried));
  let list: FixedList;
  try {
    list = await fix();
  } catch (e) {
    if (!(e instanceof AdminError) || e.failure !== "refused") throw e;
    const left = (await lists.open().catch(() => [])).filter((x) => leftover(x.fixed_at, x.server_time));
    if (left.length === 0) throw e;
    for (const old of left) await revision().then((r) => lists.discard({ id: old.target_list }, r, rationale, attempt())).catch(() => undefined);
    list = await fix();
  }
  const stageTry = attempt();
  try {
    return await once(async () => api.command("bulk_revocation.add_target_list", "bulk-revocations", await revision(), rationale, { target_list: list.id, digest: list.digest }, stageTry));
  } catch (e) {
    await revision().then((r) => lists.discard(list, r, rationale, attempt())).catch(() => undefined);
    throw e;
  }
}
