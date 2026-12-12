import type { Locale } from "../shared/types";
import { local } from "../planning/copy";
import { purposeOf } from "../planning/purposes";
import { screenLabel } from "./service-ia";
import { interimCopy, interimScreen } from "./interim-panels";

export function pageTitleOf(l: Locale, id: string): string {
  return local(l, screenLabel(id));
}

export function pageDescriptionOf(l: Locale, id: string): string | undefined {
  return interimScreen(id) ? undefined : purposeOf(l, id);
}

export function dataSourceDetailOf(l: Locale, id: string | undefined, detail: string): string {
  return id && interimScreen(id) ? local(l, interimCopy.about) : detail;
}
