import { useEffect, useRef } from "react";
import { local } from "../planning/copy";
import { planningUrl } from "../planning/routing";
import type { Locale } from "../shared/types";
import { serviceQuery } from "./service-navigation";
import { screenTabText } from "./ScreenTabLabel";
import { t } from "../modules/onboarding/setup/screen-copy";
import "./connection-journey.css";

export type ConnectionPanel = "list" | "sources" | "settlement" | "invoices";

export function connectionPanel(params: URLSearchParams): ConnectionPanel {
  if (params.has("connection") || params.has("view")) return "sources";
  const task = params.get("task");
  return task === "settlement" || task === "invoices" ? task : "list";
}

export function ConnectionNav({
  l,
  params,
  tab,
  views,
  history,
  schedule,
}: {
  l: Locale;
  params: URLSearchParams;
  tab: string;
  views: readonly { key: string; labelKo: string }[];
  history: boolean;
  schedule: boolean;
}) {
  const query = serviceQuery(params, "S01");
  const active =
    connectionPanel(params) === "sources" && tab !== "connections"
      ? tab
      : connectionPanel(params);
  const nav = useRef<HTMLElement>(null);
  useEffect(() => {
    const item = nav.current?.querySelector<HTMLElement>(
      '[aria-current="page"]',
    );
    if (
      item &&
      nav.current &&
      nav.current.scrollWidth > nav.current.clientWidth
    )
      item.scrollIntoView({ inline: "nearest", block: "nearest" });
  }, [active, l]);
  const link = (
    id: string,
    label: string,
    changes: Record<string, string> = {},
    path = "/connections",
  ) => (
    <a
      key={id}
      data-task={id}
      aria-current={active === id ? "page" : undefined}
      href={planningUrl(path, query, changes)}
    >
      {label}
    </a>
  );
  return (
    <nav
      className="connection-nav"
      aria-label={t(l, "journey.title")}
      ref={nav}
    >
      {link("list", t(l, "journey.list"))}
      {history && link("history", t(l, "journey.history"), {}, "/imports")}
      {schedule &&
        link(
          "schedule",
          t(l, "journey.schedule"),
          { schedule: "1" },
          "/onboarding",
        )}
      {link("sources", t(l, "journey.sources"), { view: "connections" })}
      {views
        .filter((v) => v.key !== "connections")
        .map((v) => link(v.key, screenTabText("S01", l, v), { view: v.key }))}
      {link("settlement", t(l, "journey.settlement"), { task: "settlement" })}
      {link("invoices", t(l, "journey.invoices"), { task: "invoices" })}
    </nav>
  );
}

export function ConnectionChoice({
  l,
  params,
}: {
  l: Locale;
  params: URLSearchParams;
}) {
  const query = serviceQuery(params, "S02");
  return (
    <div className="connection-choice">
      <section>
        <h2>
          {local(l, ["AWS 비용 연결", "Connect AWS costs", "ربط تكاليف AWS"])}
        </h2>
        <p>
          {local(l, [
            "AWS 계정과 수집 범위를 지정하고 S3로 내보낸 비용 파일을 연결합니다.",
            "Choose an AWS account and scope, then connect cost files exported to S3.",
            "حدّد حساب AWS ونطاق الجمع ثم اربط ملفات التكلفة المصدّرة إلى S3.",
          ])}
        </p>
        <a
          className="cloud-primary-link"
          href={planningUrl("/onboarding", query, { setup: "manual" })}
        >
          {t(l, "hub.connect")}
        </a>
      </section>
      <section>
        <h2>
          {local(l, [
            "FOCUS 연결 연습",
            "Try FOCUS collection",
            "تجربة جمع بيانات FOCUS",
          ])}{" "}
          <span>{t(l, "journey.demo")}</span>
        </h2>
        <p>
          {local(l, [
            "예시 서비스로 수집 과정을 연습합니다. 실제 계정에 접속하거나 청구서를 발행하지 않습니다.",
            "Practice collection with sample services. No cloud access or invoicing.",
            "جرّب جمع البيانات بخدمات نموذجية دون الوصول إلى حسابات فعلية أو إصدار فواتير.",
          ])}
        </p>
        <a
          className="connection-secondary"
          href={planningUrl("/onboarding", query, { setup: "demo" })}
        >
          {local(l, [
            "데모 서비스 선택",
            "Choose a demo service",
            "اختيار خدمة تجريبية",
          ])}
        </a>
      </section>
    </div>
  );
}
