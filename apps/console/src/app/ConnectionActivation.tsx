import { useEffect, useState } from "react";
import { Button } from "../shared/controls/Button";
import { text } from "../shared/copy";
import type { Locale } from "../shared/types";
import { connectionLabel } from "./CollectedCosts";
import { scheduleText, type Item, type useSchedule } from "./schedule-view";

type Props = Pick<ReturnType<typeof useSchedule>, "load" | "busy"> & {
  l: Locale;
  demo: boolean;
  accounts: Item[];
  requireChoice: boolean;
  manage: (id: string) => string;
};

export function ConnectionActivation({
  l,
  demo,
  accounts,
  requireChoice,
  load,
  busy,
  manage,
}: Props) {
  const t = (en: string, ko: string, ar: string) => text(l, en, ko, ar);
  const { label, time, interval } = scheduleText(l, demo);
  const [selection, select] = useState<Item | undefined>(() =>
    !requireChoice && accounts.length === 1 ? accounts[0] : undefined,
  );
  const [changed, setChanged] = useState(false);
  const [submitted, setSubmitted] = useState("");
  const item = accounts.find(
    (x) =>
      x.id === selection?.id &&
      x.pin === selection.pin &&
      x.account === selection.account &&
      x.start === selection.start &&
      x.end === selection.end,
  );
  const outdated =
    !!selection &&
    (!item || (!busy && item.revision !== selection.revision && !item.enabled));
  useEffect(() => {
    if (outdated) {
      select(undefined);
      setChanged(true);
      setSubmitted("");
    }
  }, [outdated]);
  const current = outdated ? undefined : item;
  const canStart =
    current &&
    !current.enabled &&
    !current.exhausted &&
    (current.status === "ready" || current.status === "paused") &&
    current.revision === selection?.revision &&
    current.start &&
    current.end &&
    current.seconds > 0;
  const activate = async () => {
    if (!current || !canStart || busy) return;
    const result = await load({
      action: "start",
      provider: current.id,
      revision: current.revision,
      pin: current.pin,
    });
    const accepted = result?.items?.find(
      (x) =>
        x.id === current.id &&
        x.pin === current.pin &&
        x.enabled &&
        x.revision > current.revision,
    );
    if (accepted) setSubmitted(accepted.id);
  };
  const account = t("Billing account", "청구 계정", "حساب الفوترة");
  const prompt = t("Select an account", "계정을 선택하세요", "اختر حسابًا");
  const resume = current?.status === "paused";
  return (
    <div className="pj-activation">
      {accounts.length === 1 && current ? (
        <div className="pj-single">
          <strong>{account}</strong>
          <bdi dir="ltr">{connectionLabel(current)}</bdi>
        </div>
      ) : (
        <label>
          {account}
          <select
            data-field="activation-account"
            disabled={busy}
            value={current?.id ?? ""}
            onChange={(e) => {
              select(accounts.find((x) => x.id === e.target.value));
              setChanged(false);
              setSubmitted("");
            }}
          >
            <option value="" disabled>
              {prompt}
            </option>
            {accounts.map((x) => (
              <option dir="ltr" key={x.id} value={x.id}>
                {connectionLabel(x)}
              </option>
            ))}
          </select>
        </label>
      )}
      {changed && (
        <p role="alert">
          {t(
            "Account or scope changed. Select the account again.",
            "계정 또는 수집 범위가 바뀌었습니다. 계정을 다시 선택하세요.",
            "تغيّر الحساب أو النطاق. اختر الحساب مجددًا.",
          )}
        </p>
      )}
      {current && (
        <>
          <dl>
            <dt>{t("Collection window", "수집 기간", "فترة الجمع")}</dt>
            <dd>
              <bdi dir="ltr">
                {current.start} – {current.end}
              </bdi>{" "}
              {t(
                "(UTC dates only, times omitted)",
                "(UTC 기준 날짜, 시각 생략)",
                "(تواريخ UTC دون الأوقات)",
              )}
            </dd>
            <dt>{t("Check interval", "확인 주기", "فترة الفحص")}</dt>
            <dd>{interval(current.seconds)}</dd>
            {current.last && (
              <>
                <dt>{t("Last verified", "마지막 검증", "آخر تحقق")}</dt>
                <dd>
                  <bdi dir="ltr">{time(current.last)}</bdi>
                </dd>
              </>
            )}
          </dl>
          {canStart && !demo && (
            <p>
              {t(
                "Automatic collection may incur storage, API or query charges.",
                "자동 수집 시 스토리지, API 또는 쿼리 비용이 발생할 수 있습니다.",
                "قد يترتب على الجمع التلقائي رسوم تخزين أو واجهة API أو استعلامات.",
              )}
            </p>
          )}
          {canStart && (
            <Button
              variant="primary"
              data-action="activate"
              busy={busy}
              busyLabel={t("Starting…", "시작 중…", "جارٍ البدء…")}
              onClick={() => void activate()}
            >
              {demo
                ? t(
                    "Start demo collection",
                    "데모 수집 시작",
                    "بدء الجمع التجريبي",
                  )
                : resume
                  ? t("Resume collection", "자동 수집 재개", "استئناف الجمع")
                  : t(
                      "Connect and start collection",
                      "연결하고 수집 시작",
                      "الاتصال وبدء الجمع",
                    )}
            </Button>
          )}
          <div className="pj-line">
            <span role="status" data-state={current.status}>
              {submitted === current.id && current.status === "queued"
                ? t(
                    "Collection scheduled. Waiting for the first result.",
                    "수집을 예약했습니다. 결과를 기다리는 중입니다.",
                    "تمت جدولة الجمع. بانتظار النتيجة.",
                  )
                : label(current)}
            </span>
            <Button
              data-action="refresh"
              variant="ghost"
              blocked={busy}
              onClick={() => void load()}
            >
              {t("Refresh", "새로고침", "تحديث")}
            </Button>
            {!busy && (
              <a data-schedule-id={current.id} href={manage(current.id)}>
                {t("Manage collection", "수집 관리", "إدارة الجمع")}
              </a>
            )}
          </div>
        </>
      )}
    </div>
  );
}
