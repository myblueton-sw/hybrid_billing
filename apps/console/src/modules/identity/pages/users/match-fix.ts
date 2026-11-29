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

export async function fixThroughList(api: AdminClient, query: UsersQuery, c: MatchCount, revision: () => Promise<string>, rationale: string): Promise<Outcome> {
  const lists = targetListClient(api, "identity.users");
  const fixTry = attempt();
  const list: FixedList = await once(async () => lists.fix(matchValues(query), { basis: c.list_version, count: c.count }, await revision(), rationale, fixTry));
  const stageTry = attempt();
  try {
    return await once(async () => api.command("bulk_revocation.add_target_list", "bulk-revocations", await revision(), rationale, { target_list: list.id, digest: list.digest }, stageTry));
  } catch (e) {
    await revision().then((r) => lists.discard(list, r, rationale, attempt())).catch(() => undefined);
    throw e;
  }
}
