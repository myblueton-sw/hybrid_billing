import contract from "../../../../../../../packages/contracts/focus/1.5.json";
export const datasets = contract.datasets;
export const digest = "37846a2ebec915d9f78013a792021d3f12978af40d929d061924de306d6a29bb";
export type Dataset = (typeof datasets)[number];
export type Conditions = Partial<Record<string, boolean>>;
export function compareHeader(dataset: Dataset, raw: string, flags: Conditions) {
  if (raw.length > 16384 || !raw.trim()) return null;
  if (/[\r\n\u2028\u2029]/.test(raw)) return null;
  const names = raw.split(/[,\t]/);
  if (names.length > 256 || names.some((name) => !name || name.length > 128 || name !== name.trim())) return null;
  const unique = new Set(names);
  const known = new Set(dataset.columns.map((c) => c.id));
  const absent = dataset.columns.filter((c) => !unique.has(c.id));
  const conditional = absent.filter((c) => c.level === "Conditional" && !c.when.some((k) => flags[k] === false));
  const required = conditional.filter((c) => c.when.every((k) => flags[k] === true));
  const extras = [...unique].filter((name) => !known.has(name));
  const extensions = extras.filter((name) => /^x_[A-Za-z0-9_]{1,126}$/.test(name)).length;
  return {
    mandatory: absent.filter((c) => c.level === "Mandatory"),
    required,
    unresolved: conditional.filter((c) => !required.includes(c)),
    duplicates: names.length - unique.size,
    unsupported: extras.length - extensions,
    extensions,
    observed: unique.size - extras.length,
  };
}
