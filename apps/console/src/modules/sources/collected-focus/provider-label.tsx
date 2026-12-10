import { createContext, useContext, type ReactNode } from "react";

export type ProviderName = { provider: string; name: string };
export type ProviderNames = Readonly<Record<string, string>>;

const none: ProviderNames = Object.freeze({});

export function providerNames(
  data: { provider_names?: ProviderName[] } | null | undefined,
): ProviderNames {
  const list = data?.provider_names;
  if (!list?.length) return none;
  return Object.freeze(Object.fromEntries(list.map((p) => [p.provider, p.name])));
}

export function providerName(
  data: { provider_names?: ProviderName[] } | null | undefined,
  id: string,
): string | undefined {
  return data?.provider_names?.find((p) => p.provider === id)?.name;
}

export function validProviderNames(
  list: unknown,
  providers: readonly string[],
): boolean {
  if (list === undefined) return true;
  if (!Array.isArray(list) || list.length > 128) return false;
  const seen = new Set<string>();
  for (const p of list) {
    if (
      !p ||
      typeof p.provider !== "string" ||
      typeof p.name !== "string" ||
      p.name.trim().length === 0 ||
      p.name.length > 128 ||
      seen.has(p.provider) ||
      !providers.includes(p.provider)
    )
      return false;
    seen.add(p.provider);
  }
  return true;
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
