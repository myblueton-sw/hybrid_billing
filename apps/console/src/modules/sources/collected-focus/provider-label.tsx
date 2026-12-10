import { createContext, useContext, type ReactNode } from "react";

export type ProviderNames = Readonly<Record<string, string>>;

const none: ProviderNames = Object.freeze({});

type Named = {
  provider_names?: unknown;
  options?: { providers?: readonly string[] };
} | null | undefined;

const nameLimit = 128;

function usableName(name: unknown): name is string {
  return typeof name === "string" && name.trim() !== "" && [...name].length <= nameLimit;
}

export function providerNames(data: Named): ProviderNames {
  const list = data?.provider_names;
  const listed = data?.options?.providers;
  if (!Array.isArray(list) || !list.length || !Array.isArray(listed)) return none;
  const found = new Map<string, string | null>();
  for (const p of list) {
    const provider = p && typeof p === "object" ? (p as { provider?: unknown }).provider : undefined;
    if (typeof provider !== "string" || !listed.includes(provider)) continue;
    const name = (p as { name?: unknown }).name;
    found.set(provider, found.has(provider) || !usableName(name) ? null : name);
  }
  const usable = [...found].filter((e): e is [string, string] => e[1] !== null);
  return usable.length ? Object.freeze(Object.fromEntries(usable)) : none;
}

export function providerName(data: Named, id: string): string | undefined {
  return providerNames(data)[id];
}

export function providerOptionText(names: ProviderNames, id: string): string {
  const name = names[id];
  return name ? `${name} (${id})` : id;
}

const ProviderNamesContext = createContext<ProviderNames>(none);

export function ProviderNamesScope({
  names,
  children,
}: {
  names: ProviderNames;
  children: ReactNode;
}) {
  return (
    <ProviderNamesContext.Provider value={names}>
      {children}
    </ProviderNamesContext.Provider>
  );
}

export function useProviderNames(): ProviderNames {
  return useContext(ProviderNamesContext);
}

export function ProviderLabel({
  id,
  names,
  isolate = false,
}: {
  id: string;
  names?: ProviderNames;
  isolate?: boolean;
}) {
  const scoped = useProviderNames();
  const name = (names ?? scoped)[id];
  if (!name) return isolate ? <bdi dir="ltr">{id}</bdi> : <>{id}</>;
  return (
    <span className="provider-label" data-provider={id}>
      <bdi>{name}</bdi>{" "}
      <span className="muted">
        <bdi dir="ltr">{id}</bdi>
      </span>
    </span>
  );
}
