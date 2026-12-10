export const kpiTierMax = [2, 3, 4, 5, 6] as const;

export function balancedColumns(count: number, max: number): number {
  if (count <= 1 || max <= 1) return 1;
  let columns = Math.ceil(count / Math.ceil(count / max));
  while (columns > 1 && count % columns === 1) columns--;
  return columns;
}

export function columnVars(count: number): Record<string, string> {
  return Object.fromEntries(kpiTierMax.map((max) => [`--kpi-c${max}`, String(balancedColumns(count, max))]));
}
