import { t, viewFields, type Props, type Text } from "../../../../shared/domain-screen-ui/finance/contracts";
import {
  Criteria,
  EmptyTable,
  Evidence,
  Intro,
  Notice,
  Panel,
  scopeInputs,
  useScreenState,
  type InputDef,
} from "../../../../shared/domain-screen-ui/finance/ui";
const inputs: readonly InputDef[] = [
  ...scopeInputs,
  {
    key: "asset",
    label: [
      "자산·미터 참조",
      "Asset or meter reference",
      "مرجع الأصل أو العداد",
    ],
    required: true,
    idOnly: true,
  },
  {
    key: "grade",
    label: [
      "측정등급 기준",
      "Measurement-grade criterion",
      "معيار درجة القياس",
    ],
    options: [
      { value: "measured", label: ["측정", "Measured", "مقاس"] },
      { value: "estimated", label: ["추정", "Estimated", "مقدر"] },
      { value: "mock", label: ["모의 측정", "Mock", "محاكاة"] },
      {
        value: "unmeasurable",
        label: ["측정불가", "Not measurable", "غير قابل للقياس"],
      },
    ],
  },
];
const lanes: readonly Text[] = [
  ["사양 변경", "Specification change", "تغيير المواصفات"],
  ["귀속 변경", "Attribution change", "تغيير الإسناد"],
  ["누락·reset", "Gaps and resets", "الفجوات وإعادة الضبط"],
  ["측정 구간", "Measurement interval", "فترة القياس"],
];
export default function Metering(props: Props) {
  const { locale: l, view, onDirty } = props;
  const [, onReview] = useScreenState(props, "B02");
  return (
    <div
      className="fin-screen fin-metering" data-layout="containers"
      dir={l === "ar" ? "rtl" : "ltr"}
      data-finance-screen="B02"
      data-view={view}
    >
      <Intro
        l={l}
        purpose={[
          "당시 자산 사양·귀속과 계측 구간을 함께 확인합니다. 수집·측정 상태와 고객 과금 적격성은 별도입니다.",
          "Inspect historical asset specifications and attribution alongside metering intervals. Collection and measurement state are separate from customer billing eligibility.",
          "افحص مواصفات الأصول وإسنادها التاريخي مع فترات القياس. حالة الجمع والقياس منفصلة عن أهلية فوترة العميل.",
        ]}
      />
      <Criteria
        l={l}
        screenId="B02"
        inputs={inputs}
        onDirty={onDirty}
        onReview={onReview}
      />
      {view === "assets" ? (
        <>
          <Panel
            title={t(l, [
              "자산·귀속 이력",
              "Asset and attribution history",
              "سجل الأصول والإسناد",
            ])}
          >
            <EmptyTable
              l={l}
              screenId="B02"
              columns={viewFields.B02.assets}
              caption={[
                "과거 유효구간별 자산",
                "Assets by historical effective interval",
                "الأصول حسب فترات السريان التاريخية",
              ]}
            />
          </Panel>
          <Panel
            title={t(l, [
              "서로 다른 사건의 시간축",
              "Separate event lanes",
              "مسارات أحداث منفصلة",
            ])}
          >
            <ul className="fin-lanes">
              {lanes.map((lane, index) => (
                <li key={index}>
                  <strong>{t(l, lane)}</strong>
                  <p>
                    {t(l, [
                      "해당 구간의 원천 근거 미연결 · 사용량 0을 뜻하지 않음",
                      "Interval source evidence not connected; not zero usage",
                      "أدلة مصدر الفترة غير متصلة؛ لا يعني صفراً للاستخدام",
                    ])}
                  </p>
                </li>
              ))}
            </ul>
          </Panel>
        </>
      ) : view === "intervals" ? (
        <Panel
          title={t(l, [
            "측정 구간·수량·단위",
            "Measurement intervals, quantity and unit",
            "فترات القياس والكمية والوحدة",
          ])}
        >
          <EmptyTable
            l={l}
            screenId="B02"
            columns={viewFields.B02.intervals}
            caption={["계측 구간", "Metering intervals", "فترات القياس"]}
          />
          <Notice
            l={l}
            text={[
              "현재 사양으로 과거를 보간하지 않습니다. 승인된 추정 정책·수량·단위가 없으면 계산 가능한 사용량으로 제시하지 않습니다.",
              "Current specifications do not interpolate history. Without an approved estimation policy, quantity and unit, usage is not presented as calculation-ready.",
              "لا تُستوفى البيانات التاريخية بالمواصفات الحالية. دون سياسة تقدير معتمدة وكمية ووحدة لا يُعرض الاستخدام كجاهز للحساب.",
            ]}
          />
        </Panel>
      ) : view === "collection" ? (
        <div className="fin-two">
          <Panel
            title={t(l, [
              "누락·reset 근거",
              "Gap and reset evidence",
              "أدلة الفجوات وإعادة الضبط",
            ])}
          >
            <Evidence l={l} screenId="B02" keys={viewFields.B02.gaps} />
          </Panel>
          <Panel
            title={t(l, [
              "완전성과 계산 적격성",
              "Completeness and calculation eligibility",
              "الاكتمال وأهلية الحساب",
            ])}
          >
            <p>
              {t(l, [
                "허용 gap·수집 주기·추정 허용 범위는 아직 확인되지 않았습니다. 모의 측정·측정불가·누락을 실제 0이나 청구 가능으로 바꾸지 않습니다.",
                "Allowed gaps, collection cadence and estimation scope are not verified. Mock, unmeasurable and missing readings are not converted to zero or billing eligibility.",
                "الفجوات المسموحة ودورة الجمع ونطاق التقدير غير متحققة. قراءات المحاكاة وغير القابلة للقياس والمفقودة لا تتحول إلى صفر أو أهلية فوترة.",
              ])}
            </p>
            <Notice
              l={l}
              text={[
                "진단 실행과 누락 검토 등록은 업무 서비스 연결 후 별도 권한으로 수행합니다.",
                "Diagnostics and gap-review registration require connected services and separate authority.",
                "تنفيذ التشخيص وتسجيل مراجعة الفجوات يتطلبان خدمات متصلة وصلاحيات منفصلة.",
              ]}
            />
          </Panel>
        </div>
      ) : (
        <Panel
          title={t(l, [
            "로그인 후 제공되는 보기",
            "Available after you sign in",
            "متاح بعد تسجيل الدخول",
          ])}
        >
          <Notice
            l={l}
            text={[
              "호스트 에너지 귀속, 사용량 명세, 프로필·용량은 VM 이력 서비스의 기록만 보여 줍니다. 이 미리보기에는 예시 값이 없습니다. 로그인하면 이 보기를 사용할 수 있습니다. 프로필·용량은 VM 이력 변경을 승인할 수 있는 설치 업무 공간 관리자에게만 표시됩니다.",
              "Host energy attribution, usage statements, and profile and capacity show only records from the VM history service. This preview has no sample values. Sign in to use these views; profile and capacity is shown only to administrators of the installation workspace who can approve VM history changes.",
              "يعرض إسناد طاقة المضيف وكشوف الاستخدام والملف والسعة سجلات خدمة سجل الأجهزة الافتراضية فقط. لا تحتوي هذه المعاينة على قيم نموذجية. سجّل الدخول لاستخدام هذه العروض؛ لا يظهر الملف والسعة إلا لمسؤولي مساحة عمل التثبيت الذين يمكنهم اعتماد تغييرات سجل الأجهزة الافتراضية.",
            ]}
          />
        </Panel>
      )}
      <p className="fin-meta">
        {t(l, [
          "원천 상세·연결 진단·누락 검토는 같은 허용 범위와 고정 참조가 있어야 연결할 수 있습니다. 아직 선택된 원천은 없습니다.",
          "Source detail, connection diagnostics and gap review require the same permitted scope and fixed reference. No source is currently selected.",
          "تفاصيل المصدر وتشخيص الاتصال ومراجعة الفجوات تتطلب النطاق المسموح نفسه ومرجعاً ثابتاً. لا يوجد مصدر مختار حالياً.",
        ])}
      </p>
    </div>
  );
}
