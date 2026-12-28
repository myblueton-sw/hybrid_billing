import { useEffect, useState } from "react";
import { text as t } from "../../../shared/copy";
import type { Locale } from "../../../shared/types";
import { useService } from "../../../service/context";
import { Button, RefreshButton } from "../../../shared/controls/Button";
import { StatusBadge } from "../../../shared/controls/StatusBadge";
import { request, ServiceError } from "../../sources/pages/live-imports/api";
import type { OnState } from "./CloudConnections";

export type Connection = {
  accountSuffix: string;
  region: string;
  state: "received" | "checking";
  period: string;
  checked: string;
  files: number;
  rows: number;
  revision: number;
};

export function validConnection(d: Connection) {
  return d && /^\d{4}$/.test(d.accountSuffix) && d.region === "us-east-1" &&
    (d.state === "received" || d.state === "checking") &&
    /^\d{4}-(0[1-9]|1[0-2])$/.test(d.period) && Number.isFinite(Date.parse(d.checked)) &&
    [d.rows,d.files,d.revision].every(n => Number.isSafeInteger(n) && n > 0);
}

export function AWSConnection({ l, csrf, onState }: { l: Locale; csrf: string; onState: OnState }) {
  const service = useService();
  const [turn, setTurn] = useState(0);
  const [result, setResult] = useState<{ data?: Connection; error?: string }>({});
  const { data, error } = result;
  useEffect(() => {
    onState(JSON.stringify({ source: "aws", state: data?.state ?? error ?? "loading" }), ["S01:hub:delivery"]);
  }, [onState, data, error]);
  useEffect(() => {
    let current: AbortController | undefined;
    const read = () => {
      current?.abort();
      setResult({});
      if (document.hidden) return;
      const controller = new AbortController();
      current = controller;
      request<Connection>("", controller.signal, {headers:{"X-CSRF-Token":csrf}}, "/api/owner/connection")
        .then(d => {
          if (!controller.signal.aborted) setResult(validConnection(d) ? {data:d} : {error:"unavailable"});
        })
        .catch(e => {
          if (!controller.signal.aborted) setResult({error:e instanceof ServiceError ? e.code : "unavailable"});
        });
    };
    read();
    const channel = typeof BroadcastChannel === "undefined" ? null : new BroadcastChannel("hb-console-session");
    if (channel) channel.onmessage = read;
    document.addEventListener("visibilitychange",read);
    const timer = window.setInterval(read,60000);
    return () => {
      current?.abort();
      channel?.close();
      document.removeEventListener("visibilitychange",read);
      window.clearInterval(timer);
    };
  }, [csrf, turn]);

  const refresh = <RefreshButton onClick={() => setTurn(v=>v+1)}>{t(l,"Refresh status","상태 새로고침","تحديث الحالة")}</RefreshButton>;
  if (!data) return <section className="src-box" role="status">
    {!error ? t(l,"Checking AWS connection…","AWS 연결 확인 중…","جارٍ التحقق من اتصال AWS…") : <>
      {error === "permission_denied" || error === "unauthenticated" ? <>
        <p>{t(l,"Sign in again to check your AWS connection.","AWS 연결을 확인하려면 다시 로그인하세요.","سجّل الدخول مجددًا للتحقق من اتصال AWS.")}</p>
        <Button onClick={service?.endSession}>{t(l,"Sign in again","다시 로그인","تسجيل الدخول مجددًا")}</Button>
      </> : <>
        <p>{t(l,"Collection status is temporarily unavailable.","현재 수집 상태를 확인할 수 없습니다.","حالة الجمع غير متاحة مؤقتًا.")}</p>
        {refresh}
      </>}
    </>}
  </section>;
  const count = (n:number) => new Intl.NumberFormat(l==="ar"?"ar-AE-u-nu-latn":l).format(n);
  return <div className="cloud-area">
    <section className="cloud-detail src-box" aria-labelledby="live-aws-heading">
      <div className="cloud-hub-head">
        <h2 id="live-aws-heading"><bdi>AWS · •••• {data.accountSuffix}</bdi></h2>
        <StatusBadge tone={data.state==="received"?"success":"info"}>{data.state==="received"
          ? t(l,"Collected","수집 완료","اكتمل الجمع") : t(l,"Checking","확인 중","جارٍ التحقق")}</StatusBadge>
        {refresh}
      </div>
      <p className="cloud-note"><bdi>CloudFormation · S3 · {data.region} · FOCUS 1.2 (CSV.gz)</bdi></p>
      <div className="cloud-conn">
        <dl className="cloud-month">
          <div><dt>{t(l,"Billing month","청구월","شهر الفوترة")}</dt><dd><bdi>{data.period}</bdi></dd></div>
          <div><dt>{t(l,"Source files","원본 파일 수","الملفات")}</dt><dd>{count(data.files)}</dd></div>
          <div><dt>{t(l,"Rows collected","수집 행 수","الصفوف")}</dt><dd>{count(data.rows)}</dd></div>
          <div><dt>{t(l,"Revision","반영 버전","الإصدار")}</dt><dd>{count(data.revision)}</dd></div>
        </dl>
      </div>
      <div className="cloud-hub-head">
        <p className="cloud-note">{t(l,"Last verified","마지막 확인","آخر تحقق")} <bdi>{new Date(data.checked).toISOString().slice(0,16).replace("T"," ")} UTC</bdi> · {t(l,"Checks every 15 minutes","15분마다 자동 확인","تحقق كل 15 دقيقة")}</p>
        <a href={"#/source-data?view=overview&lang="+l}>{t(l,"View AWS costs","AWS 비용 보기","عرض تكاليف AWS")}</a>
      </div>
    </section>
  </div>;
}
