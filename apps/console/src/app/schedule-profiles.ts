import { text } from "../shared/copy";
import type { Locale } from "../shared/types";

export function scheduleProfiles(l: Locale) {
  const t = (en: string, ko: string, ar: string) => text(l, en, ko, ar);
  const bucket = t("Export bucket", "내보내기 버킷", "حاوية التصدير");
  const read = t(
    "Allow listing and reading the approved delivery prefix in the specified bucket and region.",
    "지정된 버킷과 리전에서 승인된 내보내기 경로의 목록 조회와 파일 읽기를 허용하세요.",
    "اسمح بسرد وقراءة الملفات في مسار التصدير المعتمد ضمن الحاوية والمنطقة المحددتين.",
  );
  const storage = (method: string) => ({ method, scope: bucket, access: read });
  const org = t("Organization", "조직", "المؤسسة");
  const account = t("Billing account", "청구 계정", "حساب الفوترة");
  return {
    aws: {
      method: "S3",
      scope: account,
      access: t(
        "Verify the approved AWS account, principal and export. Allow read access to the export files in S3.",
        "승인된 AWS 계정과 접근 주체, 내보내기 설정을 확인하고 S3 내보내기 파일 읽기를 허용하세요.",
        "تحقق من حساب AWS والهوية والتصدير المعتمدين واسمح بقراءة ملفات التصدير في S3.",
      ),
    },
    azure: {
      method: "Blob Storage",
      scope: t("Export container", "내보내기 컨테이너", "حاوية التصدير"),
      access: t(
        "Allow the approved Microsoft Entra application to list and read blobs in the export container.",
        "승인된 Microsoft Entra 앱에 내보내기 컨테이너의 Blob 목록 조회와 읽기 권한을 부여하세요.",
        "اسمح لتطبيق Microsoft Entra المعتمد بسرد وقراءة الكائنات في حاوية التصدير.",
      ),
    },
    oci: {
      method: "FOCUS Reports",
      scope: t("Tenancy", "테넌시", "المستأجر"),
      access: t(
        "Allow the approved OCI profile to read cost reports in the tenancy’s home region.",
        "승인된 OCI 프로필로 테넌시의 홈 리전에서 비용 보고서를 읽을 수 있도록 설정하세요.",
        "اسمح لملف OCI المعتمد بقراءة تقارير التكلفة في المنطقة الرئيسية للمستأجر.",
      ),
    },
    alibaba: storage("OSS"),
    huawei: storage("OBS"),
    nebius: storage("Object Storage"),
    ovh: storage("Object Storage"),
    stackit: storage("Object Storage"),
    tencent: storage("COS"),
    gcp: {
      method: "BigQuery",
      scope: account,
      access: t(
        "Allow jobs.create and tables.getData for the approved BigQuery project and view. Confirm the query byte limit and estimated cost.",
        "승인된 BigQuery 프로젝트와 뷰에 jobs.create 및 tables.getData 권한을 설정하고 쿼리 바이트 한도와 예상 비용을 확인하세요.",
        "اسمح بصلاحيتي jobs.create وtables.getData لمشروع BigQuery والعرض المعتمدين وتحقق من حد البايتات والتكلفة المتوقعة.",
      ),
    },
    snowflake: {
      method: "SQL",
      scope: org,
      access: t(
        "Confirm the ORGANIZATION_BILLING_VIEWER role and warehouse access. Check query costs.",
        "ORGANIZATION_BILLING_VIEWER 역할과 웨어하우스 접근 권한, 쿼리 비용을 확인하세요.",
        "تحقق من دور ORGANIZATION_BILLING_VIEWER والوصول لمستودع البيانات وتكلفة الاستعلام.",
      ),
    },
    databricks: {
      method: "SQL",
      scope: account,
      access: t(
        "Allow the approved SQL warehouse and billing view. Check compute charges. Estimates are excluded from billing.",
        "승인된 SQL 웨어하우스와 청구 뷰 접근 권한 및 연산 비용을 확인하세요. 예상 금액은 청구에서 제외됩니다.",
        "تحقق من الوصول إلى مستودع SQL وعرض الفوترة وتكاليف الحوسبة. تُستبعد التقديرات من الفوترة.",
      ),
    },
    cloudflare: {
      method: "API v2",
      scope: account,
      access: t(
        "Allow billing reads for the approved Cloudflare account.",
        "승인된 Cloudflare 계정에 청구 정보 읽기 권한을 부여하세요.",
        "اسمح بقراءة الفوترة لحساب Cloudflare المعتمد.",
      ),
    },
    coreweave: {
      method: "API",
      scope: org,
      access: t(
        "Verify Billing Viewer access for the organization. This source provides usage only.",
        "조직의 Billing Viewer 권한을 확인하세요. 사용량만 수집합니다.",
        "تحقق من صلاحية Billing Viewer للمؤسسة. يوفر المصدر بيانات الاستخدام فقط.",
      ),
    },
    grafana: {
      method: "API",
      scope: org,
      access: t(
        "Allow org-billing-focus:read for the approved organization.",
        "승인된 조직에 org-billing-focus:read 권한을 부여하세요.",
        "امنح صلاحية org-billing-focus:read للمؤسسة المعتمدة.",
      ),
    },
    ibm: {
      method: "API",
      scope: t("Enterprise", "기업", "المؤسسة"),
      access: t(
        "Verify Usage Reports Viewer access for enterprise usage reports.",
        "기업 사용량 보고서에 대한 Usage Reports Viewer 권한을 확인하세요.",
        "تحقق من صلاحية Usage Reports Viewer لتقارير استخدام المؤسسة.",
      ),
    },
    magalu: {
      method: "Consumption API",
      scope: account,
      access: t(
        "Verify tally-consumption-api access for the Consumption API.",
        "Consumption API의 tally-consumption-api 접근 권한을 확인하세요.",
        "تحقق من صلاحية tally-consumption-api للوصول إلى Consumption API.",
      ),
    },
    vercel: {
      method: "API",
      scope: t("Team or organization", "팀 또는 조직", "الفريق أو المؤسسة"),
      access: t(
        "Confirm billing access for the selected team or organization and prevent duplicate coverage.",
        "선택한 팀 또는 조직의 청구 정보 조회 권한과 수집 범위 중복 여부를 확인하세요.",
        "تحقق من صلاحيات الفوترة للفريق أو المؤسسة وتجنب تداخل النطاقات.",
      ),
    },
    atlas: {
      method: "API",
      scope: t(
        "Organization and invoice",
        "조직 및 청구서",
        "المؤسسة والفاتورة",
      ),
      access: t(
        "Confirm Organization Billing Viewer access, invoice and approved download host.",
        "Organization Billing Viewer 권한과 청구서, 승인된 다운로드 호스트를 확인하세요.",
        "تحقق من صلاحية Organization Billing Viewer والفاتورة ومضيف التنزيل المعتمد.",
      ),
    },
    pinecone: {
      method: "Enterprise API",
      scope: org,
      access: t(
        "Enterprise API access is required. Confirm the organization and approved download host.",
        "Enterprise API 이용 권한이 필요합니다. 조직과 승인된 다운로드 호스트를 확인하세요.",
        "يلزم الوصول إلى Enterprise API. تحقق من المؤسسة ومضيف التنزيل المعتمد.",
      ),
    },
    redis: {
      method: "API",
      scope: account,
      access: t(
        "Allow the approved account and user to generate cost reports.",
        "승인된 계정과 사용자에게 비용 보고서 생성 권한을 부여하세요.",
        "اسمح للحساب والمستخدم المعتمدين بإنشاء تقارير التكلفة.",
      ),
    },
  };
}
