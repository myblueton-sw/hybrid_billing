import { sumDecimals } from "../claim-history/model";
import type { Explanation, Line } from "./explain-api";
import type { Money } from "./runs-api";

type Entry = { line: Line; amount: string };
type Service = Money & { key: string; name: string; entries: Entry[] };
export type Provider = Money & { key: string; name: string; services: Service[] };

function matches(actual: Money[], expected: Money[]) {
  if (new Set(expected.map((m) => m.currency)).size !== expected.length) return false;
  const currencies = new Set([...actual, ...expected].map((m) => m.currency));
  for (const currency of currencies) {
    const amounts = actual.filter((m) => m.currency === currency).map((m) => m.amount);
    const target = expected.find((m) => m.currency === currency);
    if (!target || !amounts.length || sumDecimals(amounts) !== sumDecimals([target.amount])) return false;
  }
  return true;
}

function descending(a: Money, b: Money) {
  const difference = sumDecimals([b.amount, a.amount.startsWith("-") ? a.amount.slice(1) : "-" + a.amount]);
  return difference === "0" ? 0 : difference.startsWith("-") ? -1 : 1;
}

export function serviceCharges(data: Explanation, items: readonly Line[], next: string): Provider[] | null {
  const { bounds, lines, top } = data;
  if (data.withheld || !lines || next || bounds.truncated || bounds.linesTruncated.length || bounds.accountsTruncated) return null;
  const t = lines.totals;
  if (!t.complete || t.count !== t.listed || items.length !== t.count || bounds.listed !== bounds.candidates) return null;
  const layers = new Map(data.layers.map((layer) => [layer.candidate, layer]));
  const candidates = new Map(top.candidates.map((candidate) => [candidate.id, candidate]));
  if (layers.size !== data.layers.length || candidates.size !== top.candidates.length || candidates.size !== bounds.listed || layers.size !== candidates.size) return null;
  const seen = new Set<string>();
  const providers = new Map<string, Provider>();
  const services = new Map<string, Service>();
  const recorded: Money[] = [];
  for (const line of items) {
    const id = JSON.stringify([line.candidate, line.id]);
    const layer = layers.get(line.candidate);
    const candidate = candidates.get(line.candidate);
    if (!candidate || !layer || seen.has(id) || layer.provider !== line.provider || layer.account !== line.account) return null;
    seen.add(id);
    if (!line.charges.length) continue;
    if (line.excluded || line.notSold) return null;
    const currency = candidate.currency;
    if (line.charges.some((ch) => ch.currency !== currency)) return null;
    const providerKey = JSON.stringify([line.provider, currency]);
    const providerName = layer.providerName || line.provider;
    let provider = providers.get(providerKey);
    if (!provider) {
      provider = { key: providerKey, name: providerName, currency, amount: "", services: [] };
      providers.set(providerKey, provider);
    }
    if (provider.name !== providerName) provider.name = line.provider;
    const name = line.productName || line.service || line.sku || "";
    const kind = line.productName ? "name" : line.service ? "service" : line.sku ? "sku" : "unknown";
    const key = JSON.stringify([providerKey, kind, name]);
    let service = services.get(key);
    if (!service) {
      service = { key, name, currency, amount: "", entries: [] };
      services.set(key, service);
      provider.services.push(service);
    }
    const amount = sumDecimals(line.charges.map((charge) => charge.amount));
    service.entries.push({ line, amount });
    recorded.push({ currency, amount });
  }
  if (!matches(recorded, t.lineCharge) || !matches([...t.lineCharge, ...t.unattached], top.charge)) return null;
  for (const service of services.values()) service.amount = sumDecimals(service.entries.map((entry) => entry.amount));
  for (const provider of providers.values()) {
    provider.amount = sumDecimals(provider.services.map((s) => s.amount));
    provider.services.sort(descending);
  }
  return [...providers.values()];
}

export function feeBreakdown(data: Explanation) {
  const totals = data.lines?.totals;
  if (data.withheld || !totals?.complete || data.bounds.truncated || data.bounds.accountsTruncated ||
      data.bounds.linesTruncated.length || !data.unattached.length ||
      !data.unattached.every(row => (row.kind === "flat" || row.kind === "discount") &&
        data.top.candidates.some(candidate => candidate.id === row.candidate)) ||
      !matches(data.unattached, totals.unattached)) return null;
  return data.unattached;
}
