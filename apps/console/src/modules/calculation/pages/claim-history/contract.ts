export const views = ["ledger", "partial", "reversals", "references"] as const;
export type View = (typeof views)[number];

export type Scope = { contract: string; component: string; instance: string };

export type ClaimComponent = {
  id: string;
  kind: string;
  billable: boolean;
  route: string;
  reference: string;
  instances: string[];
  billing: string;
};

export type ClaimRevision = {
  number: number;
  from: string;
  to: string;
  effective_to: string;
  path: string;
  state: string;
  author: string;
  approver: string;
  approved_at: string;
  components: ClaimComponent[];
};

export type ClaimReversal = {
  id: string;
  application: string;
  quantity: string;
  amount: string;
  state: string;
  author: string;
  approver: string;
  written_at: string;
  approved_at: string;
};

export type ClaimApplication = {
  id: string;
  scope: Scope;
  start: string;
  end: string;
  mode: string;
  source: string;
  quantity: string;
  amount: string;
  currency: string;
  calculation: string;
  origin: string;
  reference: string;
  state: string;
  reversed_quantity: string;
  reversed_amount: string;
  confirmed_at: string;
  reversals: ClaimReversal[] | null;
};

export type ClaimRemaining = { application: string; scope: Scope; quantity: string; amount: string };

export type ClaimSource = {
  source: string;
  quantity: string;
  amount: string;
  currency: string;
  used_quantity: string;
  used_amount: string;
  remaining: ClaimRemaining[];
};

export type ClaimHold = {
  id: string;
  kind: string;
  state: string;
  scope: Scope;
  start: string;
  end: string;
  reason: string;
  count: number;
  applications: string[];
};

export type ContractRef = { id: string; name: string; buyer: string; buyerName: string; currency: string; state: string };

export type Read<T> = { kind: "ok"; value: T } | { kind: "none" } | { kind: "failed"; code: string };

export type CoverageRead = { scope: Scope; read: Read<ClaimApplication[]>; more: boolean };

export type ContractTrace = {
  contract: ContractRef;
  revisions: Read<ClaimRevision[]>;
  coverage: CoverageRead[];
  externals: Read<ClaimApplication[]>;
  holds: Read<ClaimHold[]>;
  externalsMore: boolean;
  holdsMore: boolean;
};

export type Trace = {
  today: string;
  contracts: ContractTrace[];
  contractsMore: boolean;
  sources: { id: string; read: Read<ClaimSource> }[];
  details: { id: string; read: Read<ClaimApplication> }[];
  detailsCapped: boolean;
};
