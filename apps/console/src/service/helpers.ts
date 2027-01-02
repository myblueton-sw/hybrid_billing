import type { Locale } from "../shared/types";
import { c } from "./copy";

export function serviceMode(loc: Pick<Location, "pathname" | "search">): boolean {
  return loc.pathname === "/activate" || new URLSearchParams(loc.search).get("service") === "api";
}

export function defaultLocale(browser = globalThis.navigator?.language || globalThis.navigator?.languages?.[0], system?: string): Locale {
  const tag = browser || system || Intl.DateTimeFormat().resolvedOptions().locale;
  const language = tag.split(/[-_]/, 1)[0].toLowerCase();
  return language === "ko" || language === "ar" ? language : "en";
}

export function localeOf(search: string, fallback?: Locale): Locale {
  const lang = new URLSearchParams(search).get("lang");
  return lang === "ko" || lang === "ar" || lang === "en" ? lang : fallback ?? defaultLocale();
}

export function shellLocale(hash: string, fallback: Locale): Locale {
  return localeOf(hash.split("?")[1] ?? "", fallback);
}

export function serviceUrl(view: "signin" | "help" | "create", l: Locale, status = ""): string {
  const q = new URLSearchParams({ service: "api", lang: l });
  if (view !== "signin") q.set("view", view);
  if (status) q.set("status", status);
  return "/?" + q.toString();
}

export function utf8Length(s: string): number {
  return new TextEncoder().encode(s).length;
}

export function asciiLower(s: string): string {
  return s.replace(/[A-Z]/g, (ch) => ch.toLowerCase());
}

export function loginValid(login: string): boolean {
  const n = utf8Length(login);
  return n >= 3 && n <= 200 && !/[\u0000-\u001f\u007f-\u009f]/.test(login);
}

export function emailValid(email: string): boolean {
  return email.length > 0 && utf8Length(email) <= 254 && email.includes("@");
}

export function passwordProblem(l: Locale, password: string, login: string): string {
  if (!password) return c.enterNew(l);
  if (utf8Length(password) < 12) return c.tooShort(l);
  if (utf8Length(password) > 256) return c.tooLong(l);
  if (password === asciiLower(login)) return c.sameAsLogin(l);
  return "";
}

export const listCursors = ["tc_oa", "tc_ca", "acc_after", "req_wa", "req_ea", "rev_a", "svc_a_after", "svc_c_after", "safter", "op_a"];

export const signInDropped = ["svc_a_selected", "svc_c_selected", "svc_c_issue", "svc_c_rotate"];

export function afterSignIn(hash: string, l: Locale): string {
  const [path, query = ""] = hash.replace(/^#/, "").split("?");
  const target = path.startsWith("/") ? path : "/home";
  const q = new URLSearchParams(query);
  for (const name of [...listCursors, ...signInDropped]) q.delete(name);
  q.set("lang", l);
  return "#" + target + "?" + q.toString();
}
