import { fragmentToken } from "./api";

export function accountGrant(input: string, origin: string, ownerConsole: boolean) {
  if (input.length > 2048) return null;
  const [location, fragment, ...extra] = input.trim().split("#");
  const token = fragmentToken(fragment ?? "");
  if (!token || extra.length) return null;
  if (location === origin + "/activate") return { token, owner: false };
  if (ownerConsole && location === origin + "/activate?owner=1&lang=ko")
    return { token, owner: true };
  return null;
}
