export type PlaceContext = Readonly<{
  workspace: string;
  user: string;
  audience: string;
  mode: string;
  scenario: string;
  persona: string;
  screen: string;
  scope: string;
  list: string;
}>;

export type Place = Readonly<{ anchor: string; offset: number; pages: number }>;

export type Outcome = "restored" | "gone" | "beyond" | "cancelled" | "expired";

const cap = 20;
const places = new Map<string, Place>();

export const placeKey = (c: PlaceContext): string => JSON.stringify([c.workspace, c.user, c.audience, c.mode, c.scenario, c.persona, c.screen, c.scope, c.list]);

const valid = (c: PlaceContext, p: Place) =>
  !!c.workspace && !!c.user && !!c.screen && !!p.anchor && p.anchor.length <= 200 && Number.isFinite(p.offset) && Number.isInteger(p.pages) && p.pages >= 1;

export function savePlace(c: PlaceContext, p: Place): boolean {
  if (!valid(c, p)) return false;
  const k = placeKey(c);
  places.delete(k);
  places.set(k, { anchor: p.anchor, offset: p.offset, pages: p.pages });
  while (places.size > cap) places.delete(places.keys().next().value as string);
  return true;
}

export function takePlace(c: PlaceContext): Place | undefined {
  const k = placeKey(c);
  const p = places.get(k);
  places.delete(k);
  return p;
}

export function clearPlaces(): void {
  places.clear();
}

export const placeCount = (): number => places.size;

type Frame = Pick<PlaceContext, "audience" | "mode" | "scenario" | "persona">;
let frame: Frame = { audience: "", mode: "", scenario: "", persona: "" };

export function setPlaceFrame(f: Frame): void {
  frame = { audience: f.audience, mode: f.mode, scenario: f.scenario, persona: f.persona };
}

export const placeContext = (who: { workspace: string; user: string }, screen: string, scope: string, list: string): PlaceContext =>
  ({ workspace: who.workspace, user: who.user, ...frame, screen, scope, list });

export const pageScroller = () => ({
  getBoundingClientRect: () => ({ top: 0 }),
  get scrollTop() { return scrollY; },
  set scrollTop(v: number) { scrollTo({ top: v, behavior: "instant" }); },
});

type Identity = { user: string; workspace: string; csrf: string } | null | undefined;

export const identityChanged = (was: Identity, next: Identity): boolean =>
  !next || !was || was.user !== next.user || was.workspace !== next.workspace || was.csrf !== next.csrf;

type Box = { getBoundingClientRect(): { top: number } };
type Scroller = Box & { scrollTop: number };

export function anchorOffset(container: Box, row: Box): number {
  return row.getBoundingClientRect().top - container.getBoundingClientRect().top;
}

const interrupts = ["wheel", "keydown", "pointerdown", "touchstart"] as const;

type Later = (step: () => void) => void;

const defaultLater = (): readonly Later[] =>
  typeof requestAnimationFrame === "function"
    ? [(step) => { requestAnimationFrame(() => step()); }, (step) => { setTimeout(step, 120); }]
    : [];

export function armRestore(target: EventTarget, timeoutMs = 1500, now: () => number = () => Date.now(), later: readonly Later[] = defaultLater()) {
  const start = now();
  let cancelled = false;
  const stop = () => { cancelled = true; off(); };
  const off = () => { for (const e of interrupts) target.removeEventListener(e, stop, true); };
  for (const e of interrupts) target.addEventListener(e, stop, true);
  return {
    run(place: Place, container: Scroller, find: (anchor: string) => Box | null, loadedAll: boolean): Outcome {
      if (cancelled) { off(); return "cancelled"; }
      if (now() - start > timeoutMs) { off(); return "expired"; }
      const settle = () => {
        const row = find(place.anchor);
        if (row) container.scrollTop += anchorOffset(container, row) - place.offset;
        return row;
      };
      if (!settle()) { off(); return loadedAll ? "gone" : "beyond"; }
      let left = later.length;
      if (left === 0) off();
      for (const wait of later) wait(() => { if (!cancelled) settle(); if (--left === 0) off(); });
      return "restored";
    },
    dispose: off,
  };
}
