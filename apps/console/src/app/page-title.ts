import type { Locale } from "../shared/types";
import { local } from "../planning/copy";
import { screenLabel } from "./service-ia";

export function pageTitleOf(l: Locale, id: string): string {
  return local(l, screenLabel(id));
}
