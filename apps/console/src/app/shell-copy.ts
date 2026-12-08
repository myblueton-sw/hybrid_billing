import type { Locale } from "../shared/types";

const pick = (l: Locale, ko: string, en: string, ar: string) => (l === "ko" ? ko : l === "ar" ? ar : en);

export const shellCopy = {
  navigation: (l: Locale) => pick(l, "내비게이션", "Navigation", "التنقل"),
  searchMenu: (l: Locale) => pick(l, "메뉴 검색", "Search menu", "البحث في القائمة"),
  account: (l: Locale) => pick(l, "내 계정", "My account", "حسابي"),
  accountOf: (l: Locale, user: string) => pick(l, `내 계정: ${user}`, `My account: ${user}`, `حسابي: ${user}`),
  environment: (l: Locale) => pick(l, "환경", "Environment", "البيئة"),
  signedInAs: (l: Locale) => pick(l, "로그인 사용자", "Signed in as", "تم تسجيل الدخول باسم"),
  exampleWorkspace: (l: Locale) => pick(l, "예제 업무 공간", "Example workspace", "مساحة تجريبية"),
};
