import type { Locale } from "../../../shared/types";
const copy: Record<string, [string, string, string]> = {
  "aws.payer": [
    "Who pays AWS for this account?",
    "이 계정의 AWS 요금은 누가 지불하나요?",
    "من يدفع لـ AWS مقابل هذا الحساب؟",
  ],
  "aws.payer.direct": [
    "We pay AWS directly",
    "AWS에 직접 지불합니다",
    "ندفع لـ AWS مباشرةً",
  ],
  "aws.payer.resell": [
    "Our customer pays us; we pay AWS",
    "고객이 우리에게 지불하고, 우리가 AWS에 지불합니다",
    "يدفع لنا عميلنا، ونحن ندفع لـ AWS",
  ],
  "aws.payer.partner": [
    "A partner bills us for AWS",
    "파트너가 AWS 요금을 우리에게 청구합니다",
    "يُصدر لنا شريكٌ فواتير AWS",
  ],
  "aws.resale": [
    "How do you bill your customers for AWS?",
    "고객에게 AWS 요금을 어떤 방식으로 청구하나요?",
    "كيف تُصدر فواتير AWS لعملائك؟",
  ],
  "aws.resale.transfer": [
    "Billing transfer: our account receives the bills of our customers' accounts",
    "결제 이전(billing transfer): 우리 계정이 고객 계정의 요금을 넘겨받습니다",
    "نقل الفوترة (billing transfer): يتلقى حسابنا فواتير حسابات عملائنا",
  ],
  "aws.resale.conductor": [
    "AWS Billing Conductor billing groups",
    "AWS Billing Conductor 결제 그룹",
    "مجموعات الفوترة في AWS Billing Conductor",
  ],
  "aws.kind": [
    "What kind of AWS account is this?",
    "어떤 유형의 AWS 계정인가요?",
    "ما نوع حساب AWS هذا؟",
  ],
  "aws.kind.standalone": [
    "Standalone account, not part of an organization",
    "단독 계정(조직에 속하지 않음)",
    "حساب مستقل لا ينتمي إلى مؤسسة",
  ],
  "aws.kind.management": [
    "Management account of an AWS organization",
    "AWS 조직의 관리 계정",
    "حساب الإدارة في مؤسسة AWS",
  ],
  "aws.kind.member": [
    "Member account of an AWS organization",
    "AWS 조직의 멤버 계정",
    "حساب عضو في مؤسسة AWS",
  ],
  "aws.scope": [
    "Which costs should this connection cover?",
    "이 연결로 어떤 비용을 가져올까요?",
    "ما التكاليف التي يشملها هذا الاتصال؟",
  ],
  "aws.scope.organization": [
    "The whole organization",
    "조직 전체",
    "المؤسسة بأكملها",
  ],
  "aws.scope.account": [
    "This account only",
    "이 계정만",
    "هذا الحساب فقط",
  ],
  "aws.scope.billing_group": [
    "One billing group",
    "결제 그룹 하나",
    "مجموعة فوترة واحدة",
  ],
  "aws.reason.scope_organization": [
    "Only a management account or a billing transfer account can export the whole organization. A member account exports its own costs only.",
    "조직 전체를 내보낼 수 있는 계정은 관리 계정이나 결제 이전을 받는 계정뿐입니다. 멤버 계정은 자기 비용만 내보낼 수 있습니다.",
    "لا يمكن تصدير تكاليف المؤسسة بأكملها إلا من حساب الإدارة أو من الحساب الذي يتلقى نقل الفوترة. يصدّر حساب العضو تكاليفه فقط.",
  ],
  "aws.reason.scope_group": [
    "Billing groups exist only with AWS Billing Conductor or billing transfer.",
    "결제 그룹은 AWS Billing Conductor나 결제 이전을 사용할 때만 있습니다.",
    "لا توجد مجموعات الفوترة إلا مع AWS Billing Conductor أو نقل الفوترة.",
  ],
  "aws.alt.scope_account": [
    "Choose “This account only”.",
    "‘이 계정만’을 선택하세요.",
    "اختر «هذا الحساب فقط».",
  ],
  "aws.basis": [
    "Which prices should the cost data show?",
    "비용 데이터에 어떤 가격을 기준으로 할까요?",
    "ما الأسعار التي تعرضها بيانات التكلفة؟",
  ],
  "aws.basis.billed": [
    "Billed: the prices AWS charges",
    "청구 기준: AWS가 청구하는 가격",
    "المفوترة: الأسعار التي تفرضها AWS",
  ],
  "aws.basis.pro_forma": [
    "Pro forma: the rates you set for a billing group",
    "프로포마(pro forma): 결제 그룹에 직접 정한 요율",
    "التقديرية (pro forma): الأسعار التي تحددها لمجموعة فوترة",
  ],
  "aws.reason.pro_forma": [
    "Pro forma data comes through a billing view. Exporting it in the FOCUS format has not been verified, and this connection reads FOCUS data only.",
    "프로포마 데이터는 결제 보기(billing view)를 통해 제공됩니다. 이를 FOCUS 형식으로 내보낼 수 있는지 아직 확인되지 않았고, 이 연결은 FOCUS 데이터만 읽습니다.",
    "تأتي البيانات التقديرية عبر عرض فوترة (billing view). لم يُتحقق بعد من تصديرها بتنسيق FOCUS، وهذا الاتصال يقرأ بيانات FOCUS فقط.",
  ],
  "aws.alt.pro_forma": [
    "Connect billed data now. Pro forma data may be supported later.",
    "지금은 청구 기준 데이터를 연결하세요. 프로포마 데이터는 나중에 지원될 수 있습니다.",
    "اربط البيانات المفوترة الآن. قد تُدعم البيانات التقديرية لاحقًا.",
  ],
  "aws.destination": [
    "Where should AWS deliver the cost data?",
    "AWS가 비용 데이터를 어디에 저장할까요?",
    "أين تُسلّم AWS بيانات التكلفة؟",
  ],
  "aws.destination.new_bucket": [
    "A new S3 bucket that the setup stack creates (recommended)",
    "설정 스택이 새로 만드는 S3 버킷(권장)",
    "حاوية S3 جديدة تنشئها حزمة الإعداد (مستحسن)",
  ],
  "aws.destination.existing_bucket": [
    "An S3 bucket you already have. Its bucket policy will be replaced.",
    "이미 있는 S3 버킷. 버킷 정책이 새 정책으로 바뀝니다.",
    "حاوية S3 موجودة لديك. ستُستبدل سياسة الحاوية الخاصة بها.",
  ],
  "aws.kms": [
    "How is that bucket encrypted?",
    "그 버킷은 어떻게 암호화되어 있나요?",
    "كيف تُشفَّر هذه الحاوية؟",
  ],
  "aws.kms.sse_s3": [
    "With S3 managed keys (SSE-S3), or not encrypted",
    "S3 관리형 키(SSE-S3)로 암호화하거나 암호화하지 않음",
    "بمفاتيح تديرها S3 (SSE-S3)، أو بلا تشفير",
  ],
  "aws.kms.kms_cmk": [
    "With a customer managed AWS KMS key",
    "고객 관리형 AWS KMS 키로 암호화",
    "بمفتاح AWS KMS يديره العميل",
  ],
  "aws.reason.bill_source": [
    "When a partner bills you through billing transfer, your account no longer receives billed cost data.",
    "파트너가 결제 이전으로 요금을 청구하면, 이 계정은 더 이상 청구 비용 데이터를 받지 않습니다.",
    "عندما يُصدر لك شريك الفواتير عبر نقل الفوترة، لا يتلقى حسابك بيانات التكلفة المفوترة بعد ذلك.",
  ],
  "aws.alt.partner_connects": [
    "Ask your partner whether they can connect from the account that receives your bills.",
    "요금을 넘겨받는 파트너 계정에서 연결할 수 있는지 파트너에게 문의하세요.",
    "اسأل شريكك عمّا إذا كان يستطيع الاتصال من الحساب الذي يتلقى فواتيرك.",
  ],
  "aws.reason.group_pro_forma": [
    "A billing group exports pro forma data, which this connection cannot read yet.",
    "결제 그룹은 프로포마 데이터를 내보내며, 이 연결은 아직 이를 읽을 수 없습니다.",
    "تصدّر مجموعة الفوترة بيانات تقديرية، ولا يستطيع هذا الاتصال قراءتها بعد.",
  ],
  "aws.alt.group_billed": [
    "Go back and choose another scope to connect billed data.",
    "이전 단계로 돌아가 다른 범위를 선택하면 청구 기준 데이터를 연결할 수 있습니다.",
    "ارجع واختر نطاقًا آخر لربط البيانات المفوترة.",
  ],
  "aws.billed": [
    "Create the setup stack, then the FOCUS 1.2 data export",
    "설정 스택을 만든 다음 FOCUS 1.2 데이터 내보내기를 만드세요",
    "أنشئ حزمة الإعداد، ثم تصدير بيانات FOCUS 1.2",
  ],
  "aws.billed_kms": [
    "Create the setup stack, the FOCUS 1.2 data export and the KMS key policy",
    "설정 스택, FOCUS 1.2 데이터 내보내기, KMS 키 정책을 차례로 만드세요",
    "أنشئ حزمة الإعداد وتصدير بيانات FOCUS 1.2 وسياسة مفتاح KMS",
  ],
  "aws.guide.stack.alt": [
    "If the link does not open the stack, sign in to the AWS account shown here and try the link again.",
    "링크로 스택이 열리지 않으면, 여기에 표시된 AWS 계정에 로그인한 뒤 링크를 다시 여세요.",
    "إذا لم يفتح الرابط الحزمة، فسجّل الدخول إلى حساب AWS الظاهر هنا ثم افتح الرابط مرة أخرى.",
  ],
  "aws.guide.data_export.alt": [
    "If you cannot find Data Exports, search for it in the AWS console. Exports are created in the us-east-1 Region.",
    "Data Exports를 찾을 수 없으면 AWS 콘솔에서 검색하세요. 내보내기는 us-east-1 리전에 만들어집니다.",
    "إذا لم تجد Data Exports، فابحث عنها في وحدة تحكم AWS. تُنشأ عمليات التصدير في منطقة us-east-1.",
  ],
  "aws.guide.key_policy.alt": [
    "Delivery to a bucket encrypted with a KMS key has not been verified. Ask your AWS key administrator to allow the export service and the read role to use the key.",
    "KMS 키로 암호화된 버킷으로의 전달은 아직 확인되지 않았습니다. AWS 키 관리자에게 내보내기 서비스와 읽기 역할이 키를 사용할 수 있도록 허용해 달라고 요청하세요.",
    "لم يُتحقق بعد من التسليم إلى حاوية مشفرة بمفتاح KMS. اطلب من مسؤول المفاتيح في AWS السماح لخدمة التصدير ودور القراءة باستخدام المفتاح.",
  ],
  "aws.guide.billing_group.alt": [
    "AWS does not document who can set up Billing Conductor outside a management account. Ask your AWS administrator.",
    "관리 계정이 아닌 계정에서 누가 Billing Conductor를 설정할 수 있는지 AWS 문서에 나와 있지 않습니다. AWS 관리자에게 문의하세요.",
    "لا توثّق AWS من يمكنه إعداد Billing Conductor خارج حساب الإدارة. اسأل مسؤول AWS لديك.",
  ],
};
export const setupCopy = (key: string, locale: Locale) =>
  copy[key]?.[["en", "ko", "ar"].indexOf(locale)] ?? key;
export const copyEntry = (key: string) =>
  Object.hasOwn(copy, key) ? copy[key] : undefined;
