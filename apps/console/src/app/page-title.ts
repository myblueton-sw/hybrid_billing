import type { Locale } from "../shared/types";
import { local } from "../planning/copy";
import { purposeOf } from "../planning/purposes";
import type { OperatingProfile } from "../service/api";
import { screenLabel } from "./service-ia";
import { interimCopy, interimScreen } from "./interim-panels";

export function pageTitleOf(l: Locale, id: string, mode: OperatingProfile = "msp"): string {
  return local(l, screenLabel(id, mode));
}

export function pageDescriptionOf(l: Locale, id: string, mode: OperatingProfile = "msp"): string | undefined {
  return interimScreen(id) ? undefined : purposeOf(l, id, mode);
}

export function dataSourceDetailOf(l: Locale, id: string | undefined, detail: string): string {
  return id && interimScreen(id) ? local(l, interimCopy.about) : detail;
}
