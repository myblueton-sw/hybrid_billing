import { useEffect, useRef, useState } from "react";
import { useService } from "../../../../service/context";
import type { ApprovalRecord } from "./contract";
import { decisionClient } from "./decision-api";
import type { Split } from "./inbox-model";
import { runBulk, type BulkUpdate } from "./bulk";

export type BulkState =
  | { phase: "idle" }
  | { phase: "confirm"; ready: ApprovalRecord[]; excluded: Split["excluded"]; rationale: string; invalid: boolean }
  | { phase: "running" | "done"; ready: ApprovalRecord[]; update: BulkUpdate };

const rationaleOk = (v: string) => !!v.trim() && new TextEncoder().encode(v).length <= 2000;

export function useBulk(refresh: () => void) {
  const service = useService();
  const [state, setState] = useState<BulkState>({ phase: "idle" });
  const abort = useRef<AbortController | null>(null);
  const refreshRef = useRef(refresh);
  refreshRef.current = refresh;
  useEffect(() => () => abort.current?.abort(), []);
  const session = service?.session;
  return {
    state,
    available: !!session,
    open(split: Split) {
      if (state.phase === "running") return;
      setState({ phase: "confirm", ready: split.ready.map((r) => structuredClone(r)), excluded: split.excluded, rationale: "", invalid: false });
    },
    edit(rationale: string) {
      if (state.phase === "confirm") setState({ ...state, rationale, invalid: false });
    },
    cancel() {
      if (state.phase === "confirm") setState({ phase: "idle" });
    },
    clear() {
      if (state.phase === "done") setState({ phase: "idle" });
    },
    async start() {
      if (state.phase !== "confirm" || !session || state.ready.length === 0) return;
      if (!rationaleOk(state.rationale)) {
        setState({ ...state, invalid: true });
        return;
      }
      const ready = state.ready, rationale = state.rationale;
      const controller = new AbortController();
      abort.current = controller;
      const first: BulkUpdate = { stage: "identity", rows: ready.map((r) => ({ id: r.id, phase: "waiting", error: "" })) };
      setState({ phase: "running", ready, update: first });
      const result = await runBulk(ready, rationale, { client: decisionClient(session), stepUp: service?.stepUp, signal: controller.signal }, (update) => {
        if (!controller.signal.aborted) setState({ phase: update.stage === "done" ? "done" : "running", ready, update });
      });
      if (controller.signal.aborted) return;
      setState({ phase: "done", ready, update: result });
      if (result.rows.some((r) => r.phase === "approved" || r.phase === "unknown")) refreshRef.current();
    },
  };
}

export type BulkBinding = ReturnType<typeof useBulk>;
