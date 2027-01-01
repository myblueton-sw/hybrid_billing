import { useCallback, useEffect, useRef, useState } from "react";
import { text } from "../shared/copy";
import type { Locale } from "../shared/types";
export const objectSources = new Set(
  "aws azure oci alibaba huawei nebius ovh stackit tencent".split(" "),
);
export type Item = {
  id: string;
  status: string;
  revision: number;
  pin?: string;
  account?: string;
  exhausted?: boolean;
  seconds: number;
  attempts: number;
  next: number;
  enabled: boolean;
  start?: string;
  end?: string;
  last?: number;
  rows?: number;
  bytes?: number;
  parts?: number;
  manifest?: boolean;
};
type View = { items?: Item[]; inactive?: boolean };

export function useSchedule(
  csrf: string,
  demo: boolean,
  native: boolean,
  skip: boolean,
) {
  const api = demo
    ? "/api/v1/demo/focus-schedule"
    : native
      ? "/api/v1/focus-schedule"
      : "/api/owner/focus-schedule";

  const [view, setView] = useState<View>();
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const pending = useRef<AbortController | null>(null);
  const submitting = useRef(false);
  const load = useCallback(
    async (command?: object) => {
      if (skip || submitting.current) return;
      submitting.current = !!command;
      pending.current?.abort();
      const ac = new AbortController();
      pending.current = ac;
      if (command) setBusy(true);
      try {
        const r = await fetch(api, {
          method: command ? "POST" : "GET",
          cache: "no-store",
          headers: {
            "X-HB-Local-Client": "1",
            "X-HB-Client": "console",
            "X-CSRF-Token": csrf,
            "Content-Type": "application/json",
          },
          body: command ? JSON.stringify(command) : undefined,
          signal: ac.signal,
        });
        if (!r.ok) throw Error(String(r.status));
        const result: View = await r.json();
        if (!ac.signal.aborted) {
          setView(result);
          setError("");
          return result;
        }
      } catch (e) {
        if (!ac.signal.aborted) {
          setView(undefined);
          setError(e instanceof Error ? e.message : "failed");
        }
      } finally {
        if (pending.current === ac) submitting.current = false;
        if (!ac.signal.aborted) setBusy(false);
      }
    },
    [api, csrf, skip],
  );
  useEffect(() => {
    if (!skip) void load();
    return () => pending.current?.abort();
  }, [load, skip]);
  const items = view?.items ?? [];
  const available = items.filter(
    (x) =>
      x.pin ||
      !items.some((y) => y.pin && y.id.split("--")[0] === x.id.split("--")[0]),
  );
  useEffect(() => {
    if (!busy && view?.items && (!demo || view.items.some((s) => s.enabled))) {
      const timer = setTimeout(() => void load(), demo ? 2200 : 10000);
      return () => clearTimeout(timer);
    }
  }, [view, busy, demo, load]);

  return { api, view, available, error, busy, load };
}
export function scheduleText(l: Locale, demo: boolean) {
  const t = (en: string, ko: string, ar: string) => text(l, en, ko, ar);
  const status: Record<string, string> = {
    reapprove: t("Scope changed", "수집 범위 변경", "تغيّر النطاق"),
    report_failed: t("Report failed", "보고서 생성 실패", "فشل التقرير"),
    interrupted: t(
      "Collection interrupted",
      "수집기 실행 중단",
      "انقطع تشغيل أداة الجمع",
    ),
    ready: t("Ready to start", "시작 가능", "جاهز للبدء"),
    paused: t("Paused", "일시 중지", "متوقف مؤقتًا"),
    queued: t("Queued", "실행 대기", "في الانتظار"),
    running: t("Checking delivery", "전송 데이터 확인 중", "جارٍ فحص الدفعة"),
    success: t("Verified", "수집 검증 완료", "تم التحقق"),
    unchanged: t("No changes", "변경 없음", "لا تغيير"),
    report_pending: t(
      "Preparing report",
      "보고서 준비 중",
      "جارٍ إعداد التقرير",
    ),
    approval: t("Setup required", "관리자 설정 필요", "يلزم إعداد المسؤول"),
    identity: t("Check identity", "인증 확인 필요", "تحقق من الهوية"),
    permission: t(
      "Check read access",
      "읽기 권한 확인 필요",
      "تحقق من إذن القراءة",
    ),
    waiting: t("Waiting for delivery", "원본 대기", "بانتظار البيانات"),
    partial: t("Incomplete delivery", "수집 결과 불완전", "دفعة ناقصة"),
    changed_delivery: t(
      "Files changed during collection",
      "수집 중 파일 변경",
      "تغيرت الملفات أثناء الجمع",
    ),
    too_large: t(
      "Reduce the source window",
      "수집 기간 축소 필요",
      "قلّص فترة الجمع",
    ),
    scope: t("Check account scope", "계정 범위 확인 필요", "تحقق من النطاق"),
    period: t("Check the period", "기간 확인 필요", "تحقق من الفترة"),
    sdk: t(
      "Connector dependency missing",
      "수집기 설치 확인 필요",
      "تحقق من تثبيت الموصل",
    ),
    reconcile_submission: t(
      "Check the existing report request",
      "기존 보고서 요청 확인 필요",
      "تحقق من طلب التقرير السابق",
    ),
  };
  const label = (x: Item) => {
    const provider = x.id.split("--")[0];
    if (
      !demo &&
      !x.exhausted &&
      x.status === "identity" &&
      (provider === "aws" || provider === "oci")
    ) {
      const name = provider.toUpperCase();
      return t(
        `Check the ${name} profile and credentials`,
        `${name} 프로필과 인증 정보를 확인하세요`,
        `تحقّق من ملف تعريف ${name} وبيانات الاعتماد`,
      );
    }
    return x.exhausted
      ? t(
          "Stopped · check source",
          "자동 중지 · 확인 필요",
          "توقف · تحقق من المصدر",
        )
      : (status[x.status] ??
        t(
          "Check the source configuration",
          "원본 설정 확인 필요",
          "تحقق من إعداد المصدر",
        ));
  };
  const time = (n?: number) =>
    n
      ? new Date(n * 1000).toISOString().slice(0, 19).replace("T", " ") + " UTC"
      : "—";

  const interval = (seconds: number) =>
    (
      ({
        30: t("30 seconds", "30초", "30 ثانية"),
        900: t("15 minutes", "15분", "15 دقيقة"),
        3600: t("Hourly", "매시간", "كل ساعة"),
        21600: t("Every six hours", "6시간마다", "كل ست ساعات"),
        86400: t("Daily", "매일", "يوميًا"),
      }) as Record<number, string>
    )[seconds] ?? "—";
  return { time, label, interval };
}
