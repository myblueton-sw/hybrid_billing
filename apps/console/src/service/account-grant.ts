import { fragmentToken } from "./api";

export function accountGrant(input: string, origin: string) {
  if (input.length > 2048) return null;
  const [location, fragment, ...extra] = input.trim().split("#");
  if (location !== origin + "/activate" || extra.length) return null;
  return fragmentToken(fragment ?? "") || null;
}
