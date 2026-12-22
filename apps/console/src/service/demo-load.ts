import { parseReplay, type Replay } from "./focus-replay";
export type DemoLoadState = "idle" | "running" | "done" | "failed";
export type DemoLoadStep = { status: string; text: string };
export type DemoLoadView = { state: DemoLoadState; steps: DemoLoadStep[]; replay?: Replay };

type Fetch = typeof fetch;

const states: readonly string[] = ["idle", "running", "done", "failed"];
export const demoLoadMaxSteps = 160;

export const demoLoadPath = "/api/v1/demo/load";
export const demoLoadPollMs = 1000;

export function parseDemoLoad(value: unknown): DemoLoadView | null {
  if (!value || typeof value !== "object") return null;
  const v = value as { state?: unknown; steps?: unknown; period?: unknown; replay?: unknown };
  if (typeof v.state !== "string" || !states.includes(v.state) || !Array.isArray(v.steps) || v.steps.length > demoLoadMaxSteps) return null;
  const steps: DemoLoadStep[] = [];
  for (const s of v.steps) {
    if (!s || typeof s !== "object") return null;
    const { status, text } = s as { status?: unknown; text?: unknown };
    if (typeof status !== "string" || typeof text !== "string" || !text) return null;
    steps.push({ status, text });
  }
  const replay = v.state === "done" ? parseReplay(v.period, v.replay) : undefined;
  return { state: v.state as DemoLoadState, steps, ...(replay && { replay }) };
}

export type DemoLoadAnswer = { kind: "view"; view: DemoLoadView } | { kind: "absent" } | { kind: "failed" };

export async function demoLoadCall(method: "GET" | "POST", csrf: string, f: Fetch = fetch.bind(globalThis)): Promise<DemoLoadAnswer> {
  try {
    const r = await f(demoLoadPath, { method, credentials: "same-origin", cache: "no-store", headers: { "X-HB-Client": "console", "X-CSRF-Token": csrf } });
    if (r.status === 404) return { kind: "absent" };
    if (!r.ok) return { kind: "failed" };
    const view = parseDemoLoad(await r.json());
    return view ? { kind: "view", view } : { kind: "failed" };
  } catch {
    return { kind: "failed" };
  }
}

export function countedSteps(view: DemoLoadView): number {
  return view.steps.filter((s) => s.status === "ok" || s.status === "skip").length;
}

export function demoActionAvailable(demo: { workspace: string } | null, workspace: string, first: DemoLoadAnswer): boolean {
  return !!demo && demo.workspace === workspace && first.kind === "view";
}
