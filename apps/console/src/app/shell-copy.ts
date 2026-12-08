import type { Locale } from "../shared/types";

const pick = (l: Locale, ko: string, en: string, ar: string) => (l === "ko" ? ko : l === "ar" ? ar : en);

export const shellCopy = {
  menu: (l: Locale) => pick(l, "메뉴", "Menu", "القائمة"),
  findScreen: (l: Locale) => pick(l, "화면 검색", "Find a screen", "البحث عن شاشة"),
  account: (l: Locale) => pick(l, "내 계정", "My account", "حسابي"),
  accountOf: (l: Locale, user: string) => pick(l, `내 계정: ${user}`, `My account: ${user}`, `حسابي: ${user}`),
  environment: (l: Locale) => pick(l, "환경", "Environment", "البيئة"),
  user: (l: Locale) => pick(l, "사용자", "User", "المستخدم"),
  exampleWorkspace: (l: Locale) => pick(l, "예제 업무 공간", "Example workspace", "مساحة تجريبية"),
};
