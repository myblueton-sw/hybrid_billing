import { useCallback, useEffect, useRef, useState } from "react";
import { problemOf, type Change, type Problem, type SetupClient, type SetupDetail } from "./api";

export type Loaded = { status: "loading" } | { status: "ready"; detail: SetupDetail } | { status: "error"; problem: Problem };

export function useSetup(client: SetupClient, id: string) {
  const [loaded, setLoaded] = useState<Loaded>({ status: "loading" });
  const [turn, setTurn] = useState(0);
  const seq = useRef(0);
  useEffect(() => {
    const mine = ++seq.current;
    setLoaded((old) => (old.status === "ready" && old.detail.id === id ? old : { status: "loading" }));
    client
      .get(id)
      .then((detail) => {
        if (seq.current === mine) setLoaded({ status: "ready", detail });
      })
      .catch((e: unknown) => {
        if (seq.current === mine) setLoaded({ status: "error", problem: problemOf(e) });
      });
  }, [client, id, turn]);
  const reload = useCallback(() => setTurn((n) => n + 1), []);
  const refresh = useCallback(async () => {
    const mine = ++seq.current;
    try {
      const detail = await client.get(id);
      if (seq.current === mine) setLoaded({ status: "ready", detail });
    } catch (e) {
      if (seq.current === mine) setLoaded({ status: "error", problem: problemOf(e) });
    }
  }, [client, id]);
  return { loaded, reload, refresh };
}

export type Saving = { busy: boolean; problem: Problem | null };

export function useSave(client: SetupClient) {
  const [saving, setSaving] = useState<Saving>({ busy: false, problem: null });
  const run = useCallback(
    async (change: Change, revision: string): Promise<Record<string, string> | null> => {
      setSaving({ busy: true, problem: null });
      try {
        const outcome = await client.send(change, revision);
        setSaving({ busy: false, problem: null });
        return outcome.fields;
      } catch (e) {
        setSaving({ busy: false, problem: problemOf(e) });
        return null;
      }
    },
    [client],
  );
  const clear = useCallback(() => setSaving({ busy: false, problem: null }), []);
  return { saving, run, clear };
}
