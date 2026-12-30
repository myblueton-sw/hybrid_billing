import type { Locale } from "../shared/types";
import {
  address,
  costSearchTerms,
  labels,
  menus,
  tr,
  type Profile,
  monthOf,
} from "./portfolio-model";

export function PortfolioNav({
  l,
  profile,
  params,
  screen,
  search,
  close,
  admin,
  reviewer,
}: {
  l: Locale;
  profile: Profile;
  params: URLSearchParams;
  screen: string;
  search: string;
  close: () => void;
  admin: boolean;
  reviewer?:boolean;
}) {
  const t = tr(l),
    names = labels(profile, t);
  const icons: Record<string, string> = {
    U01: "home",
    U04: "reports",
    O04: "customers",
    O01: "customers",
    O03: "invoices",
    S04: "costs",
    S03: "data",
    S01: "data",
    B03: profile === "group" ? "administration" : "invoices",
    B08: "billing",
    I01: "invoices",
    R01: "reports",
    M01: "administration",
  };
  const items = menus[profile].filter((id) =>
    [names[id], costSearchTerms(profile, id)].join(" ").toLowerCase().includes(search.trim().toLowerCase()),
  );
  const sections = [
    { id: "customers", title: t("Customers", "고객 관리", "إدارة العملاء"), pages: ["U04","O04","O03"] },
    { id: "costs", title: t("Costs", "비용", "التكاليف"), pages: ["S03","S04","B03"] },
    { id: "billing", title: t("Billing", "청구", "الفوترة"), pages: ["B08","I01"] },
  ];
  const link = (id: string) => (
    <a key={id} data-menu={id} onClick={close}
      aria-current={id === screen ? "page" : undefined}
      href={address(l, profile, params, id)}>
      <span>{names[id]}</span>
    </a>
  );
  const grouped = profile === "msp" && !search.trim();
  const back = "&portfolio=" + profile + "&returnMonth=" + monthOf(params);
  return (
    <nav
      className="service-navigation pf-nav"
      aria-label={t("Main menu", "주 메뉴", "القائمة الرئيسية")}
    >
      <div className="service-business">
        {items.filter(id => id === "U01" || id === "R01" || !grouped).sort((a,b) => {
          const order = (id: string) => id === "U01" ? 0 : id === "R01" ? 1 : 2;
          return order(a) - order(b);
        }).map(id => (
          <div key={id} data-section={icons[id]} className="service-direct">
            {link(id)}
          </div>
        ))}
        {grouped && sections.map(section => (
          <details key={section.id} data-section={section.id} name="msp-sections" open={section.pages.includes(screen)}>
            <summary>{section.title}</summary>
            {section.pages.filter(id => items.includes(id)).map(link)}
          </details>
        ))}
        {!items.length && (
          <p role="status">
            {t(
              "No matching menu",
              "일치하는 메뉴가 없습니다.",
              "لا توجد نتائج",
            )}
          </p>
        )}
      </div>
      {reviewer && !search && <div className="service-administration"><a onClick={close} href={"#/approvals?practice=1&lang="+l+back}>{t("Approval inbox","승인함","صندوق الاعتماد")}</a></div>}
      {admin && profile !== "personal" && !search && (
        <div className="service-administration">
          {profile === "msp" && (
            <a
              onClick={close}
              href={"#/credits-cases?practice=1&lang=" + l + back}
            >
              {t("Customer inquiries", "고객 문의", "استفسارات العملاء")}
            </a>
          )}
          <a onClick={close} href={profile==="msp"?address(l,profile,params,"U01",{practice:"1",returnMonth:monthOf(params)}):"#/home?practice=1&lang=" + l + back}>
            {t("All operations tools", "전체 운영 도구", "كل أدوات التشغيل")}
          </a>
        </div>
      )}
    </nav>
  );
}
