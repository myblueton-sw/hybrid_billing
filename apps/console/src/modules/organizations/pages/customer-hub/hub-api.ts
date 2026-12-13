import { Malformed } from "../../../calculation/pages/billing-runs/runs-api";

export type Reader = { read(path: string): Promise<Record<string, unknown>> };

export type Named = { id: string; name: string };
export type Money = { currency: string; amount: string };
export type ChargeFigure = { currency: string; amount: string; previous: string; change: string; changeAbsent: string };
export type MarginFigure = {
  currency: string; basis: string; charge: string; cost: string; margin: string; percent: string; absent: string;
  previousCost: string; previousMargin: string; costChange: string; marginChange: string; changeAbsent: string;
};
export type NextAction = { code: string; kind: string; id: string; period: string };
export type StateNote = { state: string; reason: string };
export type AccountCounts = { charged: number; total: number; unknown: number; truncated: boolean };
export type Run = { cycle: string; status: string };
export type Scan = { scanned: number; stopped: boolean; budget: number };

export type ListRow = {
  id: string; name: string; type: string; parent: string; legalEntity: string; accounts: AccountCounts | null; charge: ChargeFigure[] | null;
  waived: Money[]; partial: string[]; chargeAbsent: string; changeAbsent: string; status: string; inquiries: StateNote; next: NextAction | null;
};
export type ListPage = {
  profile: string; period: string; source: string; run: Run | null; types: string[]; typeSource: string; matched: number; rows: ListRow[]; next: string;
  scan: Scan; omitted: string[];
};

export type BillingProfile = { id: string; name: string; issuer: Named; buyer: Named; payer: Named | null; path: string; currency: string; state: string };
export type Header = { id: string; name: string; type: string; kind: string; parent: Named | null; legalEntity: Named | null; profiles: BillingProfile[]; currencies: string[] };
export type ContractStatus = { contract: string; name: string; status: string; blockers: string[] };
export type Summary = {
  run: Run | null; status: string; contracts: ContractStatus[]; charge: ChargeFigure[] | null; margin: MarginFigure[] | null; waived: Money[];
  partial: string[]; previousPartial: string[]; chargeAbsent: string; changeAbsent: string; next: NextAction | null;
};
export type Component = { id: string; kind: string; billable: boolean };
export type ContractPanel = {
  id: string; name: string; profile: string; state: string; start: string; end: string; currency: string; cycle: string;
  terms: { revision: number; seller: string; path: string; components: Component[] } | null; paymentTerms: StateNote;
};
export type Layer = { level: string; rules: string[]; types: string[] };
export type Pricing = {
  contract: string; candidate: string; policy: string; version: string; mode: string; currency: string; basis: string;
  record: { id: string; number: number; digest: string } | null; template: string; layers: Layer[];
};
export type Attribution = { via: string; from: string; until: string };
export type AccountRow = {
  id: string; name: string; provider: string; attribution: Attribution[]; inPeriod: boolean; data: { period: string; state: string }[];
  charged: string; reason: string; candidates: string[];
};
export type ChargeMonth = {
  period: string; closed: boolean; status: string; charge: Money[]; margin: MarginFigure[]; waived: Money[]; partial: string[]; absent: string; contracts: string[];
};
export type Approval = { id: string; kind: string; status: string; amount: Money[] };
export type Detail = {
  profile: string; period: string; source: string; amountBasis: string; header: Header; summary: Summary | null; contracts: ContractPanel[];
  pricing: Pricing[] | null; accounts: { rows: AccountRow[]; truncated: boolean } | null; scan: Scan; charges: { rows: ChargeMonth[]; truncated: boolean } | null;
  approvals: Approval[] | null; invoices: StateNote; inquiries: StateNote; omitted: string[];
};

type Obj = Record<string, unknown>;
const isObj = (v: unknown): v is Obj => !!v && typeof v === "object" && !Array.isArray(v);
const idForm = /^[A-Za-z0-9._:-]{1,128}$/;
const periodForm = /^\d{4}-(0[1-9]|1[0-2])$/;
const currencyForm = /^[A-Z]{3}$/;
const decimalForm = /^-?(0|[1-9]\d*)(\.\d{1,38})?$/;

export const validPeriod = (v: string) => periodForm.test(v);
export const validId = (v: string) => idForm.test(v);

function need(ok: boolean, where: string): void {
  if (!ok) throw new Malformed(where);
}
function obj(v: unknown, where: string): Obj {
  need(isObj(v), where);
  return v as Obj;
}
function arr(v: unknown, where: string): unknown[] {
  need(Array.isArray(v), where);
  return v as unknown[];
}
function opt(o: Obj, k: string, where: string): string {
  const v = o[k];
  if (v === undefined || v === null) return "";
  need(typeof v === "string" && v.length <= 512, `${where}.${k}`);
  return v as string;
}
function req(o: Obj, k: string, where: string, form?: RegExp): string {
  const v = o[k];
  need(typeof v === "string" && (!form || form.test(v)), `${where}.${k}`);
  return v as string;
}
function amount(o: Obj, k: string, where: string): string {
  const v = opt(o, k, where);
  need(v === "" || decimalForm.test(v), `${where}.${k}`);
  return v;
}
function num(o: Obj, k: string, where: string): number {
  const v = o[k];
  need(typeof v === "number" && Number.isInteger(v) && v >= 0, `${where}.${k}`);
  return v as number;
}
function strings(v: unknown, where: string): string[] {
  if (v === undefined || v === null) return [];
  return arr(v, where).map((s, i) => {
    need(typeof s === "string", `${where}[${i}]`);
    return s as string;
  });
}

function moneyOf(v: unknown, where: string): Money {
  const o = obj(v, where);
  return { currency: req(o, "currency", where, currencyForm), amount: amount(o, "amount", where) };
}
function moneyList(v: unknown, where: string): Money[] {
  if (v === undefined || v === null) return [];
  return arr(v, where).map((m, i) => moneyOf(m, `${where}[${i}]`));
}
function chargeOf(v: unknown, where: string): ChargeFigure {
  const o = obj(v, where);
  return {
    currency: req(o, "currency", where, currencyForm), amount: amount(o, "amount", where), previous: amount(o, "previous", where),
    change: amount(o, "change", where), changeAbsent: opt(o, "change_absent", where),
  };
}
function chargeList(v: unknown, where: string): ChargeFigure[] | null {
  if (v === undefined || v === null) return null;
  return arr(v, where).map((m, i) => chargeOf(m, `${where}[${i}]`));
}
function marginOf(v: unknown, where: string): MarginFigure {
  const o = obj(v, where);
  return {
    currency: req(o, "currency", where, currencyForm), basis: opt(o, "cost_basis", where), charge: amount(o, "charge", where), cost: amount(o, "cost", where),
    margin: amount(o, "margin", where), percent: amount(o, "margin_percent", where), absent: opt(o, "absent_reason", where),
    previousCost: amount(o, "previous_cost", where), previousMargin: amount(o, "previous_margin", where), costChange: amount(o, "cost_change", where),
    marginChange: amount(o, "margin_change", where), changeAbsent: opt(o, "change_absent", where),
  };
}
function marginList(v: unknown, where: string): MarginFigure[] {
  if (v === undefined || v === null) return [];
  return arr(v, where).map((m, i) => marginOf(m, `${where}[${i}]`));
}
function nextOf(v: unknown, where: string): NextAction | null {
  if (v === undefined || v === null) return null;
  const o = obj(v, where);
  const t = obj(o.target, `${where}.target`);
  const period = opt(t, "period", `${where}.target`);
  need(period === "" || validPeriod(period), `${where}.target.period`);
  return { code: req(o, "code", where), kind: req(t, "kind", `${where}.target`), id: req(t, "id", `${where}.target`, idForm), period };
}
function stateOf(v: unknown, where: string): StateNote {
  const o = obj(v, where);
  return { state: req(o, "state", where), reason: opt(o, "reason", where) };
}
function runOf(v: unknown, where: string): Run | null {
  if (v === undefined || v === null) return null;
  const o = obj(v, where);
  return { cycle: opt(o, "cycle", where), status: req(o, "status", where) };
}
function scanOf(v: unknown, where: string): Scan {
  if (v === undefined || v === null) return { scanned: 0, stopped: false, budget: 0 };
  const o = obj(v, where);
  return { scanned: num(o, "scanned", where), stopped: o.stopped === true, budget: num(o, "budget", where) };
}
function namedOf(v: unknown, where: string): Named | null {
  if (v === undefined || v === null) return null;
  const o = obj(v, where);
  return { id: req(o, "id", where, idForm), name: opt(o, "name", where) };
}

function rowOf(v: unknown, where: string): ListRow {
  const o = obj(v, where);
  const a = o.accounts === undefined || o.accounts === null ? null : obj(o.accounts, `${where}.accounts`);
  return {
    id: req(o, "id", where, idForm), name: opt(o, "name", where), type: req(o, "type", where), parent: opt(o, "parent", where), legalEntity: opt(o, "legal_entity", where),
    accounts: a ? { charged: num(a, "charged", `${where}.accounts`), total: num(a, "total", `${where}.accounts`), unknown: num(a, "unknown", `${where}.accounts`), truncated: a.truncated === true } : null,
    charge: chargeList(o.charge, `${where}.charge`), waived: moneyList(o.waived, `${where}.waived`), partial: strings(o.charge_partial, `${where}.charge_partial`),
    chargeAbsent: opt(o, "charge_absent", where), changeAbsent: opt(o, "change_absent", where), status: opt(o, "status", where),
    inquiries: o.open_inquiries ? stateOf(o.open_inquiries, `${where}.open_inquiries`) : { state: "unavailable", reason: "" }, next: nextOf(o.next_action, `${where}.next_action`),
  };
}

export function listOf(body: unknown): ListPage {
  const o = obj(body, "customers");
  need(o.schema === 1, "customers.schema");
  const period = req(o, "period", "customers", periodForm);
  return {
    profile: opt(o, "profile", "customers"), period, source: req(o, "period_source", "customers"), run: runOf(o.run, "customers.run"),
    types: strings(o.types, "customers.types"), typeSource: opt(o, "type_source", "customers"), matched: num(o, "matched", "customers"),
    rows: arr(o.customers, "customers.customers").map((r, i) => rowOf(r, `customers.customers[${i}]`)), next: opt(o, "next", "customers"),
    scan: scanOf(o.account_scan, "customers.account_scan"), omitted: strings(o.omitted_sections, "customers.omitted_sections"),
  };
}

function profileOf(v: unknown, where: string): BillingProfile {
  const o = obj(v, where);
  return {
    id: req(o, "id", where, idForm), name: opt(o, "name", where), issuer: namedOf(o.issuer, `${where}.issuer`) ?? { id: "", name: "" },
    buyer: namedOf(o.buyer, `${where}.buyer`) ?? { id: "", name: "" }, payer: namedOf(o.payer, `${where}.payer`), path: opt(o, "path", where),
    currency: opt(o, "currency", where), state: opt(o, "state", where),
  };
}
function headerOf(v: unknown): Header {
  const o = obj(v, "customer");
  return {
    id: req(o, "id", "customer", idForm), name: opt(o, "name", "customer"), type: req(o, "type", "customer"), kind: opt(o, "party_kind", "customer"),
    parent: namedOf(o.parent, "customer.parent"), legalEntity: namedOf(o.legal_entity, "customer.legal_entity"),
    profiles: arr(o.billing_profiles ?? [], "customer.billing_profiles").map((p, i) => profileOf(p, `customer.billing_profiles[${i}]`)),
    currencies: strings(o.currencies, "customer.currencies"),
  };
}
function summaryOf(v: unknown): Summary | null {
  if (v === undefined || v === null) return null;
  const o = obj(v, "summary");
  return {
    run: runOf(o.run, "summary.run"), status: opt(o, "status", "summary"),
    contracts: arr(o.contracts ?? [], "summary.contracts").map((c, i) => {
      const w = `summary.contracts[${i}]`;
      const co = obj(c, w);
      return { contract: req(co, "contract", w, idForm), name: opt(co, "contract_name", w), status: opt(co, "status", w), blockers: strings(co.blockers, `${w}.blockers`) };
    }),
    charge: chargeList(o.charge, "summary.charge"), margin: o.margin === null || o.margin === undefined ? null : marginList(o.margin, "summary.margin"),
    waived: moneyList(o.waived, "summary.waived"), partial: strings(o.charge_partial, "summary.charge_partial"), previousPartial: strings(o.previous_partial, "summary.previous_partial"),
    chargeAbsent: opt(o, "charge_absent", "summary"), changeAbsent: opt(o, "change_absent", "summary"), next: nextOf(o.next_action, "summary.next_action"),
  };
}
function contractOf(v: unknown, where: string): ContractPanel {
  const o = obj(v, where);
  const t = o.terms === undefined || o.terms === null ? null : obj(o.terms, `${where}.terms`);
  return {
    id: req(o, "id", where, idForm), name: opt(o, "name", where), profile: opt(o, "billing_profile", where), state: opt(o, "state", where), start: opt(o, "start", where),
    end: opt(o, "end", where), currency: opt(o, "currency", where), cycle: opt(o, "cycle", where),
    terms: t ? {
      revision: num(t, "revision", `${where}.terms`), seller: opt(t, "seller", `${where}.terms`), path: opt(t, "path", `${where}.terms`),
      components: arr(t.components ?? [], `${where}.terms.components`).map((c, i) => {
        const co = obj(c, `${where}.terms.components[${i}]`);
        return { id: opt(co, "id", where), kind: opt(co, "kind", where), billable: co.seller_billable === true };
      }),
    } : null,
    paymentTerms: o.payment_terms ? stateOf(o.payment_terms, `${where}.payment_terms`) : { state: "unavailable", reason: "" },
  };
}
function pricingOf(v: unknown, where: string): Pricing {
  const o = obj(v, where);
  const r = o.pricing_record === undefined || o.pricing_record === null ? null : obj(o.pricing_record, `${where}.pricing_record`);
  return {
    contract: opt(o, "contract", where), candidate: opt(o, "candidate", where), policy: opt(o, "policy", where), version: opt(o, "version", where), mode: opt(o, "mode", where),
    currency: opt(o, "currency", where), basis: opt(o, "cost_basis", where),
    record: r ? { id: opt(r, "id", where), number: typeof r.number === "number" ? r.number : 0, digest: opt(r, "digest", where) } : null, template: opt(o, "template", where),
    layers: arr(o.layers ?? [], `${where}.layers`).map((x, i) => {
      const lo = obj(x, `${where}.layers[${i}]`);
      return { level: opt(lo, "level", where), rules: strings(lo.rules, `${where}.layers[${i}].rules`), types: strings(lo.types, `${where}.layers[${i}].types`) };
    }),
  };
}
function accountOf(v: unknown, where: string): AccountRow {
  const o = obj(v, where);
  return {
    id: req(o, "id", where), name: opt(o, "name", where), provider: opt(o, "provider", where),
    attribution: arr(o.attribution ?? [], `${where}.attribution`).map((a, i) => {
      const ao = obj(a, `${where}.attribution[${i}]`);
      return { via: opt(ao, "via", where), from: opt(ao, "from", where), until: opt(ao, "until", where) };
    }),
    inPeriod: o.attributed_in_period === true,
    data: arr(o.data ?? [], `${where}.data`).map((d, i) => {
      const dd = obj(d, `${where}.data[${i}]`);
      return { period: req(dd, "period", `${where}.data[${i}]`, periodForm), state: req(dd, "state", `${where}.data[${i}]`) };
    }),
    charged: req(o, "charged", where), reason: opt(o, "charged_reason", where), candidates: strings(o.candidates, `${where}.candidates`),
  };
}
function monthOf(v: unknown, where: string): ChargeMonth {
  const o = obj(v, where);
  return {
    period: req(o, "period", where, periodForm), closed: o.run_closed === true, status: opt(o, "status", where), charge: moneyList(o.charge, `${where}.charge`),
    margin: marginList(o.margin, `${where}.margin`), waived: moneyList(o.waived, `${where}.waived`), partial: strings(o.charge_partial, `${where}.charge_partial`),
    absent: opt(o, "charge_absent", where), contracts: strings(o.contracts, `${where}.contracts`).filter(validId),
  };
}
function sectionOf<T>(v: unknown, where: string, row: (r: unknown, w: string) => T): { rows: T[]; truncated: boolean } | null {
  if (v === undefined || v === null) return null;
  const o = obj(v, where);
  return { rows: arr(o.rows ?? [], `${where}.rows`).map((r, i) => row(r, `${where}.rows[${i}]`)), truncated: o.truncated === true };
}

export function detailOf(body: unknown): Detail {
  const o = obj(body, "detail");
  need(o.schema === 1, "detail.schema");
  return {
    profile: opt(o, "profile", "detail"), period: req(o, "period", "detail", periodForm), source: req(o, "period_source", "detail"), amountBasis: opt(o, "amount_basis", "detail"),
    header: headerOf(o.customer), summary: summaryOf(o.summary), contracts: arr(o.contracts ?? [], "contracts").map((c, i) => contractOf(c, `contracts[${i}]`)),
    pricing: o.pricing === undefined || o.pricing === null ? null : arr(o.pricing, "pricing").map((p, i) => pricingOf(p, `pricing[${i}]`)),
    accounts: sectionOf(o.accounts, "accounts", accountOf), scan: scanOf(o.account_scan, "account_scan"), charges: sectionOf(o.charges, "charges", monthOf),
    approvals: o.approvals === undefined || o.approvals === null ? null : arr(o.approvals, "approvals").map((a, i) => {
      const w = `approvals[${i}]`;
      const ao = obj(a, w);
      return { id: req(ao, "id", w, idForm), kind: opt(ao, "kind", w), status: opt(ao, "status", w), amount: moneyList(ao.amount, `${w}.amount`) };
    }),
    invoices: o.invoices ? stateOf(o.invoices, "invoices") : { state: "unavailable", reason: "" },
    inquiries: o.inquiries ? stateOf(o.inquiries, "inquiries") : { state: "unavailable", reason: "" }, omitted: strings(o.omitted_sections, "omitted_sections"),
  };
}

export type ListQuery = { period: string; q: string; type: string; after: string };

export function listPath(query: ListQuery): string {
  const p = new URLSearchParams();
  if (query.period) p.set("period", query.period);
  if (query.q) p.set("q", query.q);
  if (query.type) p.set("type", query.type);
  if (query.after) p.set("after", query.after);
  const s = p.toString();
  return `/customers${s ? "?" + s : ""}`;
}

export function detailPath(id: string, period: string): string {
  return `/customers/${encodeURIComponent(id)}${period ? "?period=" + encodeURIComponent(period) : ""}`;
}

export async function loadList(reader: Reader, query: ListQuery): Promise<ListPage> {
  return listOf(await reader.read(listPath(query)));
}

export async function loadDetail(reader: Reader, id: string, period: string): Promise<Detail> {
  return detailOf(await reader.read(detailPath(id, period)));
}
