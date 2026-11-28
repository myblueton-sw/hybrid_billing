export type FullCheck =
  | { state: "not-run" }
  | { state: "running"; checked: number }
  | { state: "finished"; checked: number; failed: number };

export type PreviewInput = { shown: number; total: number | null; check: FullCheck };

export type CheckLine =
  | { kind: "not-run" }
  | { kind: "running"; checked: number }
  | { kind: "passed"; total: number }
  | { kind: "failed"; failed: number; checked: number }
  | { kind: "incomplete"; checked: number; total: number }
  | { kind: "off" };

export type PreviewView = { valid: boolean; line: CheckLine };

const whole = (n: number) => Number.isInteger(n) && n >= 0;

export function previewView(p: PreviewInput): PreviewView {
  const total = p.total;
  const valid = whole(p.shown) && (total === null || (whole(total) && p.shown <= total));
  if (!valid) return { valid, line: { kind: "off" } };
  const c = p.check;
  if (c.state === "not-run") return { valid, line: { kind: "not-run" } };
  if (!whole(c.checked) || (total !== null && c.checked > total)) return { valid, line: { kind: "off" } };
  if (c.state === "running") return { valid, line: { kind: "running", checked: c.checked } };
  if (!whole(c.failed) || c.failed > c.checked) return { valid, line: { kind: "off" } };
  if (c.failed > 0) return { valid, line: { kind: "failed", failed: c.failed, checked: c.checked } };
  if (total === null) return { valid, line: { kind: "off" } };
  if (c.checked < total) return { valid, line: { kind: "incomplete", checked: c.checked, total } };
  return { valid, line: { kind: "passed", total } };
}
