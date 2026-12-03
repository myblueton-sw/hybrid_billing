import type { Locale } from "../../../../shared/types";
import type { ApprovalKind, ApprovalWhy, Flow } from "./approval-model";

type W = [string, string, string];
const t = (l: Locale, w: W) => (l === "ko" ? w[1] : l === "ar" ? w[2] : w[0]);
const fill = (text: string, values: Record<string, string | number>) => text.replace(/\{(\w+)\}/g, (_, k: string) => String(values[k] ?? ""));

const words = {
  voidPropose: ["Propose a void", "무효 처리 제안", "اقتراح إلغاء"],
  voidApprove: ["Approve the void", "무효 처리 승인", "اعتماد الإلغاء"],
  voidWithdraw: ["Withdraw the void proposal", "무효 처리 제안 철회", "سحب اقتراح الإلغاء"],
  correctionPropose: ["Propose a revision correction", "개정 정정 제안", "اقتراح تصحيح النسخة"],
  correctionApprove: ["Approve the correction", "정정 승인", "اعتماد التصحيح"],
  correctionWithdraw: ["Withdraw the correction proposal", "정정 제안 철회", "سحب اقتراح التصحيح"],
  profilePropose: ["Propose a profile change", "프로필 변경 제안", "اقتراح تغيير الملف"],
  profileApprove: ["Approve the profile change", "프로필 변경 승인", "اعتماد تغيير الملف"],
  profileWithdraw: ["Withdraw the profile proposal", "프로필 변경 제안 철회", "سحب اقتراح تغيير الملف"],
  twoPersonLead: [
    "Needs another person with the right to approve.",
    "권한이 있는 다른 사람의 승인이 필요합니다.",
    "يلزم اعتماد شخص آخر يملك الصلاحية.",
  ],
  voidProposeNote: [
    "Nothing is voided until another person with the right approves. A voided run is never ready to bill again.",
    "권한이 있는 다른 사람이 승인하기 전에는 무효 처리되지 않습니다. 무효 처리된 실행은 다시 청구 가능 상태가 되지 않습니다.",
    "لا يُلغى شيء حتى يعتمده شخص آخر يملك الصلاحية. التشغيل المُلغى لا يعود جاهزًا للفوترة أبدًا.",
  ],
  voidApproveNote: [
    "Approving voids this run now. If the proposer no longer holds the right, the server closes the proposal instead and nothing is voided.",
    "승인하면 이 실행이 바로 무효 처리됩니다. 제안자에게 더 이상 권한이 없으면 서버가 대신 제안을 닫고 아무것도 무효 처리하지 않습니다.",
    "الاعتماد يُلغي هذا التشغيل الآن. إن لم يعد المقترِح يملك الصلاحية، يُغلق الخادم الاقتراح بدلًا من ذلك ولا يُلغى شيء.",
  ],
  voidWithdrawNote: ["Withdrawing removes the proposal. The run is unchanged.", "철회하면 제안이 삭제됩니다. 실행은 바뀌지 않습니다.", "السحب يزيل الاقتراح، ولا يتغيّر التشغيل."],
  correctionProposeNote: [
    "If approved, the chosen revision becomes current and every live run of this document above it is voided. A blocker above the chosen revision makes the server refuse.",
    "승인되면 선택한 개정이 현재 개정이 되고, 그보다 높은 이 문서의 모든 활성 실행이 무효 처리됩니다. 선택한 개정보다 높은 차단 실행이 있으면 서버가 거부합니다.",
    "إن اعتُمد، تصبح النسخة المختارة هي الحالية ويُلغى كل تشغيل حيّ لهذا المستند أعلى منها. يرفض الخادم إن وُجد مانع أعلى من النسخة المختارة.",
  ],
  correctionApproveNote: [
    "Approving makes r{to} current and voids every live run of this document above r{to}. If the proposer no longer holds the right, the server closes the proposal instead and nothing is corrected.",
    "승인하면 r{to}이 현재 개정이 되고 r{to}보다 높은 이 문서의 모든 활성 실행이 무효 처리됩니다. 제안자에게 더 이상 권한이 없으면 서버가 대신 제안을 닫고 아무것도 정정하지 않습니다.",
    "الاعتماد يجعل r{to} النسخة الحالية ويُلغي كل تشغيل حيّ لهذا المستند أعلى من r{to}. إن لم يعد المقترِح يملك الصلاحية، يُغلق الخادم الاقتراح بدلًا من ذلك ولا يُصحَّح شيء.",
  ],
  correctionWithdrawNote: ["Withdrawing removes the proposal. No run changes.", "철회하면 제안이 삭제됩니다. 어떤 실행도 바뀌지 않습니다.", "السحب يزيل الاقتراح، ولا يتغيّر أي تشغيل."],
  profileProposeNote: [
    "Only the accepted bases change here; every other profile field stays as implemented, and the profile stays provisional. The profile applies to the whole installation.",
    "여기에서는 허용 기준만 바뀝니다. 다른 프로필 항목은 구현된 값 그대로이며 프로필은 계속 임시입니다. 프로필은 설치 전체에 적용됩니다.",
    "تتغيّر هنا الأسس المقبولة فقط؛ وتبقى حقول الملف الأخرى كما نُفِّذت، ويبقى الملف مؤقتًا. ينطبق الملف على التثبيت كله.",
  ],
  profileApproveNote: [
    "Approving makes v{version} the active profile for the whole installation. If the proposer no longer holds the right, the server closes the proposal instead and nothing changes.",
    "승인하면 v{version}이 설치 전체의 활성 프로필이 됩니다. 제안자에게 더 이상 권한이 없으면 서버가 대신 제안을 닫고 아무것도 바뀌지 않습니다.",
    "الاعتماد يجعل الإصدار {version} الملف النشط للتثبيت كله. إن لم يعد المقترِح يملك الصلاحية، يُغلق الخادم الاقتراح بدلًا من ذلك ولا يتغيّر شيء.",
  ],
  profileWithdrawNote: ["Withdrawing removes the proposal. The active profile is unchanged.", "철회하면 제안이 삭제됩니다. 활성 프로필은 바뀌지 않습니다.", "السحب يزيل الاقتراح، ولا يتغيّر الملف النشط."],
  noApproveRight: [
    "You cannot do this: it needs the right to propose and approve reconciliation changes.",
    "이 작업을 할 수 없습니다. 대사 변경 제안·승인 권한이 필요합니다.",
    "لا يمكنك ذلك: يلزم حق اقتراح تغييرات المطابقة واعتمادها.",
  ],
  proposedByYou: ["You proposed this, so another person with the right must approve it.", "내가 제안했으므로 권한이 있는 다른 사람이 승인해야 합니다.", "أنت من اقترح هذا، لذا يجب أن يعتمده شخص آخر يملك الصلاحية."],
  notProposer: ["Only its proposer ({who}) can withdraw it.", "제안자({who})만 철회할 수 있습니다.", "لا يسحبه إلا مقترِحه ({who})."],
  runVoided: [
    "This run is already voided, so the pending void cannot be approved; its proposer can withdraw it.",
    "이 실행은 이미 무효 처리되어 대기 중인 무효 처리를 승인할 수 없습니다. 제안자가 철회할 수 있습니다.",
    "هذا التشغيل مُلغى بالفعل، فلا يمكن اعتماد الإلغاء المعلّق؛ ويمكن لمقترِحه سحبه.",
  ],
  firstRevision: [
    "This document is at its first revision, so there is no lower revision to correct to.",
    "이 문서는 첫 개정이므로 정정할 더 낮은 개정이 없습니다.",
    "هذا المستند في نسخته الأولى، فلا توجد نسخة أدنى للتصحيح إليها.",
  ],
  noActiveProfile: ["No active profile is recorded, so there is nothing to change.", "기록된 활성 프로필이 없어 변경할 대상이 없습니다.", "لا يوجد ملف نشط مسجّل، فلا شيء لتغييره."],
  voidBlocked: ["A void would be refused now: {reason} {code}", "지금은 무효 처리가 거부됩니다: {reason} {code}", "سيُرفض الإلغاء الآن: {reason} {code}"],
  correctionBlocked: [
    "A correction would be refused now: run {run} at r{revision} — {reason} {code}",
    "지금은 정정이 거부됩니다: 실행 {run}, r{revision} — {reason} {code}",
    "سيُرفض التصحيح الآن: التشغيل {run} عند r{revision} — {reason} {code}",
  ],
  to: ["Correct to revision", "정정할 개정", "التصحيح إلى النسخة"],
  toHint: [
    "Only the revisions that no listed blocker refuses are offered.",
    "표시된 차단 실행이 거부하지 않는 개정만 제공합니다.",
    "لا تُعرض إلا النسخ التي لا يرفضها أي مانع مُدرج.",
  ],
  incomplete: [
    "Not every blocker is listed, so the server may still refuse a revision offered here.",
    "모든 차단 실행이 표시되지는 않으므로 여기에 제공된 개정도 서버가 거부할 수 있습니다.",
    "ليست كل الموانع مُدرجة، فقد يرفض الخادم نسخة معروضة هنا.",
  ],
  bases: ["Accepted bases", "허용 기준", "الأسس المقبولة"],
  basesHint: ["The proposed version accepts runs against these bases only.", "제안하는 버전은 이 기준의 실행만 허용합니다.", "يقبل الإصدار المقترَح التشغيلات وفق هذه الأسس فقط."],
  run: ["Run", "실행", "التشغيل"],
  document: ["Document", "문서", "المستند"],
  from: ["Current revision", "현재 개정", "النسخة الحالية"],
  toFact: ["Proposed revision", "제안된 개정", "النسخة المقترَحة"],
  reason: ["Void reason", "무효 사유", "سبب الإلغاء"],
  proposer: ["Proposer", "제안자", "المقترِح"],
  activeVersion: ["Active version", "활성 버전", "الإصدار النشط"],
  pendingVersion: ["Proposed version", "제안된 버전", "الإصدار المقترَح"],
  stale: [
    "The server answered {code}: the proposal changed since you read it. It was withdrawn, closed, decided or replaced, or the run or document changed. Nothing was approved. Read again below before you decide.",
    "서버 응답은 {code}입니다. 조회한 뒤 제안이 바뀌었습니다. 철회·종결·결정·교체되었거나 실행 또는 문서가 바뀌었습니다. 승인된 것은 없습니다. 결정하기 전에 아래에서 다시 조회한 내용을 확인하세요.",
    "أجاب الخادم بـ {code}: تغيّر الاقتراح منذ قراءته؛ فقد سُحب أو أُغلق أو بُتّ فيه أو استُبدل، أو تغيّر التشغيل أو المستند. لم يُعتمد شيء. راجع ما قُرئ أدناه قبل أن تقرّر.",
  ],
  staleProfile: [
    "The server answered {code}: the pending proposal is not the one you approved. It was withdrawn, closed, decided or replaced, or its bases differ from those shown. Nothing was approved. Read again below before you decide.",
    "서버 응답은 {code}입니다. 대기 중인 제안이 내가 승인한 제안이 아닙니다. 철회·종결·결정·교체되었거나 기준이 표시된 것과 다릅니다. 승인된 것은 없습니다. 결정하기 전에 아래에서 다시 조회한 내용을 확인하세요.",
    "أجاب الخادم بـ {code}: الاقتراح المعلّق ليس الذي اعتمدته؛ فقد سُحب أو أُغلق أو بُتّ فيه أو استُبدل، أو تختلف أسسه عن المعروضة. لم يُعتمد شيء. راجع ما قُرئ أدناه قبل أن تقرّر.",
  ],
  freshProfile: ["Pending version and bases now:", "지금 대기 중인 버전과 기준:", "الإصدار والأسس المعلّقة الآن:"],
  self: [
    "The server answered {code}: you proposed this, so another person with the right must approve it.",
    "서버 응답은 {code}입니다. 내가 제안했으므로 권한이 있는 다른 사람이 승인해야 합니다.",
    "أجاب الخادم بـ {code}: أنت من اقترح هذا، لذا يجب أن يعتمده شخص آخر يملك الصلاحية.",
  ],
  voidProposeConflict: [
    "The server answered {code}: the data changed since the last read, or a void is already pending from another person or with another reason, or the run was voided for another reason. Confirming again reads the revision again.",
    "서버 응답은 {code}입니다. 마지막 조회 뒤 데이터가 바뀌었거나, 다른 사람이나 다른 사유의 무효 처리가 이미 대기 중이거나, 실행이 다른 사유로 무효 처리되었습니다. 다시 확정하면 리비전을 다시 읽습니다.",
    "أجاب الخادم بـ {code}: تغيّرت البيانات منذ آخر قراءة، أو يوجد إلغاء معلّق من شخص آخر أو بسبب آخر، أو أُلغي التشغيل لسبب آخر. التأكيد مجددًا يعيد قراءة المراجعة.",
  ],
  voidWithdrawConflict: [
    "The server answered {code}: the data changed since the last read, or the pending void has another reason. Confirming again reads the revision again.",
    "서버 응답은 {code}입니다. 마지막 조회 뒤 데이터가 바뀌었거나 대기 중인 무효 처리의 사유가 다릅니다. 다시 확정하면 리비전을 다시 읽습니다.",
    "أجاب الخادم بـ {code}: تغيّرت البيانات منذ آخر قراءة، أو للإلغاء المعلّق سبب آخر. التأكيد مجددًا يعيد قراءة المراجعة.",
  ],
  correctionProposeConflict: [
    "The server answered {code}: the data changed since the last read, or r{from} is no longer the current revision, or another correction is already pending. Confirming again reads the revision again.",
    "서버 응답은 {code}입니다. 마지막 조회 뒤 데이터가 바뀌었거나, r{from}이 더 이상 현재 개정이 아니거나, 다른 정정이 이미 대기 중입니다. 다시 확정하면 리비전을 다시 읽습니다.",
    "أجاب الخادم بـ {code}: تغيّرت البيانات منذ آخر قراءة، أو لم تعد r{from} النسخة الحالية، أو يوجد تصحيح آخر معلّق. التأكيد مجددًا يعيد قراءة المراجعة.",
  ],
  correctionWithdrawConflict: [
    "The server answered {code}: the data changed since the last read, or the pending correction is a different one. Confirming again reads the revision again.",
    "서버 응답은 {code}입니다. 마지막 조회 뒤 데이터가 바뀌었거나 대기 중인 정정이 다른 정정입니다. 다시 확정하면 리비전을 다시 읽습니다.",
    "أجاب الخادم بـ {code}: تغيّرت البيانات منذ آخر قراءة، أو التصحيح المعلّق مختلف. التأكيد مجددًا يعيد قراءة المراجعة.",
  ],
  profileProposeConflict: [
    "The server answered {code}: the data changed since the last read, or the active version changed, or another profile change is already pending. Confirming again reads the revision again.",
    "서버 응답은 {code}입니다. 마지막 조회 뒤 데이터가 바뀌었거나, 활성 버전이 바뀌었거나, 다른 프로필 변경이 이미 대기 중입니다. 다시 확정하면 리비전을 다시 읽습니다.",
    "أجاب الخادم بـ {code}: تغيّرت البيانات منذ آخر قراءة، أو تغيّر الإصدار النشط، أو يوجد تغيير آخر معلّق على الملف. التأكيد مجددًا يعيد قراءة المراجعة.",
  ],
  profileWithdrawConflict: [
    "The server answered {code}: the pending proposal is not the one shown. The data changed since the last read, another version is pending, or its bases differ from those shown. Nothing was withdrawn. Read again below before you decide.",
    "서버 응답은 {code}입니다. 대기 중인 제안이 표시된 제안이 아닙니다. 마지막 조회 뒤 데이터가 바뀌었거나, 다른 버전이 대기 중이거나, 기준이 표시된 것과 다릅니다. 철회된 것은 없습니다. 결정하기 전에 아래에서 다시 조회한 내용을 확인하세요.",
    "أجاب الخادم بـ {code}: الاقتراح المعلّق ليس المعروض؛ فقد تغيّرت البيانات منذ آخر قراءة، أو يوجد إصدار آخر معلّق، أو تختلف أسسه عن المعروضة. لم يُسحب شيء. راجع ما قُرئ أدناه قبل أن تقرّر.",
  ],
  freshProposal: ["Read again just now", "방금 다시 조회한 내용", "ما قُرئ للتو"],
  proposalChanged: [
    "The pending proposal changed since this page read it, so nothing was sent. The section was read again; check the proposal shown now.",
    "이 화면이 읽은 뒤 대기 중인 제안이 바뀌어 아무것도 보내지 않았습니다. 해당 영역을 다시 읽었으니 지금 표시된 제안을 확인하세요.",
    "تغيّر الاقتراح المعلّق منذ أن قرأته هذه الصفحة، فلم يُرسَل شيء. أُعيدت قراءة القسم؛ راجع الاقتراح المعروض الآن.",
  ],
  freshNone: ["No proposal is pending now.", "지금 대기 중인 제안이 없습니다.", "لا يوجد اقتراح معلّق الآن."],
  freshPending: ["Pending now, proposed by {who}.", "지금 대기 중이며 제안자는 {who}입니다.", "معلّق الآن، اقترحه {who}."],
  freshFailed: ["It could not be read again.", "다시 조회하지 못했습니다.", "تعذّرت إعادة قراءته."],
  lostRight: [
    "The proposer no longer holds the right, so the server closed the proposal. Nothing was {done}.",
    "제안자에게 더 이상 권한이 없어 서버가 제안을 닫았습니다. {done} 것은 없습니다.",
    "لم يعد المقترِح يملك الصلاحية، فأغلق الخادم الاقتراح. لم يُنفَّذ أي {done}.",
  ],
  doneVoid: ["voided", "무효 처리된", "إلغاء"],
  doneCorrection: ["corrected", "정정된", "تصحيح"],
  doneProfile: ["changed", "변경된", "تغيير"],
  voidProposed: [
    "Void of run {run} proposed. Another person with the right must approve it.",
    "실행 {run}의 무효 처리를 제안했습니다. 권한이 있는 다른 사람이 승인해야 합니다.",
    "اقتُرح إلغاء التشغيل {run}. يجب أن يعتمده شخص آخر يملك الصلاحية.",
  ],
  voided: ["Run {run} voided.", "실행 {run}을 무효 처리했습니다.", "أُلغي التشغيل {run}."],
  voidWithdrawn: ["Void proposal for run {run} withdrawn.", "실행 {run}의 무효 처리 제안을 철회했습니다.", "سُحب اقتراح إلغاء التشغيل {run}."],
  correctionProposed: [
    "Correction of {document} from r{from} to r{to} proposed. Another person with the right must approve it.",
    "{document}을 r{from}에서 r{to}로 정정하도록 제안했습니다. 권한이 있는 다른 사람이 승인해야 합니다.",
    "اقتُرح تصحيح {document} من r{from} إلى r{to}. يجب أن يعتمده شخص آخر يملك الصلاحية.",
  ],
  correctionApproved: [
    "Correction of {document} to r{to} approved. Runs voided: {voided}.",
    "{document}을 r{to}로 정정하는 것을 승인했습니다. 무효 처리된 실행: {voided}",
    "اعتُمد تصحيح {document} إلى r{to}. التشغيلات المُلغاة: {voided}.",
  ],
  correctionApprovedNone: [
    "Correction of {document} to r{to} approved. No run was voided.",
    "{document}을 r{to}로 정정하는 것을 승인했습니다. 무효 처리된 실행은 없습니다.",
    "اعتُمد تصحيح {document} إلى r{to}. لم يُلغى أي تشغيل.",
  ],
  correctionWithdrawn: ["Correction proposal for {document} withdrawn.", "{document}의 정정 제안을 철회했습니다.", "سُحب اقتراح تصحيح {document}."],
  profileProposed: [
    "Profile v{version} proposed. Another person with the right must approve it.",
    "프로필 v{version}을 제안했습니다. 권한이 있는 다른 사람이 승인해야 합니다.",
    "اقتُرح الإصدار {version} من الملف. يجب أن يعتمده شخص آخر يملك الصلاحية.",
  ],
  profileActive: ["Profile v{version} is now active.", "프로필 v{version}이 이제 활성입니다.", "أصبح الإصدار {version} من الملف نشطًا."],
  profileWithdrawn: ["Profile proposal v{version} withdrawn.", "프로필 v{version} 제안을 철회했습니다.", "سُحب اقتراح الإصدار {version} من الملف."],
  otherState: ["The server answered with the state {state}.", "서버가 {state} 상태로 응답했습니다.", "أجاب الخادم بالحالة {state}."],
} satisfies Record<string, W>;

export type ApprovalKey = keyof typeof words;
export const ac = (l: Locale, key: ApprovalKey, values?: Record<string, string | number>) => (values ? fill(t(l, words[key]), values) : t(l, words[key]));

export const whyKey: Record<ApprovalWhy, ApprovalKey> = {
  noApproveRight: "noApproveRight", proposedByYou: "proposedByYou", notProposer: "notProposer", runVoided: "runVoided", firstRevision: "firstRevision", noActiveProfile: "noActiveProfile",
};

export const doneWord: Record<Flow, ApprovalKey> = { void: "doneVoid", correction: "doneCorrection", profile: "doneProfile" };

export const conflictKey: Partial<Record<ApprovalKind, ApprovalKey>> = {
  voidPropose: "voidProposeConflict", voidWithdraw: "voidWithdrawConflict", correctionPropose: "correctionProposeConflict", correctionWithdraw: "correctionWithdrawConflict",
  profilePropose: "profileProposeConflict", profileWithdraw: "profileWithdrawConflict",
};

const notAvailable: W = ["The run is not available, or it was removed by retention", "실행을 볼 수 없거나 보존 기한으로 제거됨", "التشغيل غير متاح أو أُزيل بموجب الاحتفاظ"];
const lostOwnRight: W = ["You no longer hold the right to approve", "나에게 더 이상 승인 권한이 없음", "لم تعد تملك صلاحية الاعتماد"];
const sealed: W = [
  "A sealed evidence bundle cites the run, or the sealed bundles cannot be checked now (temporary)",
  "봉인된 근거 묶음이 실행을 인용하거나, 지금 봉인 묶음을 확인할 수 없음(일시적)",
  "حزمة أدلة مختومة تستشهد بالتشغيل، أو تعذّر التحقق من الحزم المختومة الآن (مؤقت)",
];
const linked: W = ["The run is linked to billing", "실행이 청구에 연결됨", "التشغيل مرتبط بالفوترة"];
const pool: W = ["The run is balanced against a shared pool", "실행이 공유 풀과 대사됨", "التشغيل مُطابَق مع مجمّع مشترك"];
const aboveOpen: W = ["A run above the chosen revision is still open", "선택한 개정보다 높은 실행이 아직 열려 있음", "تشغيل أعلى من النسخة المختارة لا يزال مفتوحًا"];
const aboveLinked: W = [
  "A run above the chosen revision is linked to billing or cited by a sealed bundle, or the sealed bundles cannot be checked now (temporary)",
  "선택한 개정보다 높은 실행이 청구에 연결되었거나 봉인 묶음에 인용되었거나, 지금 봉인 묶음을 확인할 수 없음(일시적)",
  "تشغيل أعلى من النسخة المختارة مرتبط بالفوترة أو تستشهد به حزمة مختومة، أو تعذّر التحقق من الحزم المختومة الآن (مؤقت)",
];
const between: W = [
  "A run between the chosen and the current revision is superseded and not voided",
  "선택한 개정과 현재 개정 사이에 대체되었지만 무효 처리되지 않은 실행이 있음",
  "تشغيل بين النسخة المختارة والحالية مُستبدَل وغير مُلغى",
];
const aboveEvicted: W = ["A run removed by retention lies above the chosen revision", "선택한 개정보다 높은 실행이 보존 기한으로 제거됨", "تشغيل أُزيل بموجب الاحتفاظ أعلى من النسخة المختارة"];
const noDocument: W = ["The document has no registered revision in this workspace", "이 업무 공간에 등록된 문서 개정이 없음", "لا توجد نسخة مسجّلة للمستند في مساحة العمل هذه"];

const causes: Record<ApprovalKind, W[]> = {
  voidPropose: [notAvailable, ["The run is already voided", "실행이 이미 무효 처리됨", "التشغيل مُلغى بالفعل"], sealed, linked, pool],
  voidApprove: [
    ["No void is pending on this run any more, or the pending void has another reason", "이 실행에 대기 중인 무효 처리가 더 이상 없거나 사유가 다름", "لم يعد على هذا التشغيل إلغاء معلّق، أو للإلغاء المعلّق سبب آخر"],
    notAvailable, lostOwnRight, sealed, linked, pool,
  ],
  voidWithdraw: [
    ["No void is pending on this run", "이 실행에 대기 중인 무효 처리가 없음", "لا يوجد إلغاء معلّق على هذا التشغيل"],
    ["You did not propose the pending void", "대기 중인 무효 처리를 내가 제안하지 않음", "لم تقترح أنت الإلغاء المعلّق"],
    notAvailable,
  ],
  correctionPropose: [noDocument, aboveOpen, aboveLinked, between, aboveEvicted],
  correctionApprove: [
    ["No correction is pending for this document any more, or the pending one is different", "이 문서에 대기 중인 정정이 더 이상 없거나 다른 정정임", "لم يعد للمستند تصحيح معلّق، أو التصحيح المعلّق مختلف"],
    noDocument, lostOwnRight, aboveOpen, aboveLinked, between, aboveEvicted,
  ],
  correctionWithdraw: [
    ["No correction is pending for this document", "이 문서에 대기 중인 정정이 없음", "لا يوجد تصحيح معلّق لهذا المستند"],
    ["You did not propose the pending correction", "대기 중인 정정을 내가 제안하지 않음", "لم تقترح أنت التصحيح المعلّق"],
  ],
  profilePropose: [
    ["No active profile is recorded", "기록된 활성 프로필이 없음", "لا يوجد ملف نشط مسجّل"],
    ["The proposed bases are the same as the active profile's", "제안한 기준이 활성 프로필과 같음", "الأسس المقترَحة مطابقة لأسس الملف النشط"],
  ],
  profileApprove: [
    ["No profile change is pending any more, or another version is pending", "대기 중인 프로필 변경이 더 이상 없거나 다른 버전이 대기 중임", "لم يعد هناك تغيير معلّق على الملف، أو يوجد إصدار آخر معلّق"],
    lostOwnRight,
  ],
  profileWithdraw: [
    ["No profile change is pending", "대기 중인 프로필 변경이 없음", "لا يوجد تغيير معلّق على الملف"],
    ["You did not propose the pending change", "대기 중인 변경을 내가 제안하지 않음", "لم تقترح أنت التغيير المعلّق"],
  ],
};

export const approvalCauses = (l: Locale, kind: ApprovalKind): string[] => causes[kind].map((w) => t(l, w));

const evictedBlocker: W = [
  "Removed by retention; blocks a correction to a revision below r{n}",
  "보존 기한으로 제거됨 · r{n}보다 낮은 개정으로 정정할 때 차단",
  "أُزيل بموجب الاحتفاظ؛ يمنع التصحيح إلى نسخة أدنى من r{n}",
];
export const evictedBlockerText = (l: Locale, revision: number) => fill(t(l, evictedBlocker), { n: revision });

const documentWords = {
  documents: ["Document revisions", "문서 개정", "نسخ المستند"],
  documentsLead: [
    "Read one document's current revision, its runs, the pending correction and the runs that would make a correction refuse.",
    "문서 하나의 현재 개정, 실행, 대기 중인 정정, 정정을 거부하게 만드는 실행을 조회합니다.",
    "اقرأ النسخة الحالية لمستند واحد وتشغيلاته والتصحيح المعلّق والتشغيلات التي تجعل التصحيح مرفوضًا.",
  ],
  issuer: ["Issuer", "발행자", "المُصدِر"],
  account: ["Account", "계정", "الحساب"],
  document: ["Document", "문서", "المستند"],
  read: ["Read the document", "문서 조회", "قراءة المستند"],
  fromRun: ["Read this run's document revisions", "이 실행의 문서 개정 조회", "قراءة نسخ مستند هذا التشغيل"],
  missing: ["Enter the issuer, account and document.", "발행자, 계정, 문서를 입력하세요.", "أدخل المُصدِر والحساب والمستند."],
  choose: ["Enter a document, or open it from a run, to see its revisions.", "문서를 입력하거나 실행에서 열면 개정이 표시됩니다.", "أدخل مستندًا أو افتحه من تشغيل لعرض نسخه."],
  notFound: ["This document is not available.", "이 문서를 볼 수 없습니다.", "هذا المستند غير متاح."],
  invalid: ["The server refused these values ({code}). Check them and read again.", "서버가 입력값을 거부했습니다({code}). 확인한 뒤 다시 조회하세요.", "رفض الخادم هذه القيم ({code}). راجعها وأعد القراءة."],
  current: ["Current revision", "현재 개정", "النسخة الحالية"],
  currentRuns: ["Runs on the current revision", "현재 개정의 실행", "تشغيلات النسخة الحالية"],
  noCurrentRuns: ["No run is recorded on the current revision.", "현재 개정에 기록된 실행이 없습니다.", "لا يوجد تشغيل مسجّل على النسخة الحالية."],
  superseded: ["Superseded runs", "대체된 실행", "التشغيلات المُستبدَلة"],
  noSuperseded: ["No superseded run is recorded.", "기록된 대체 실행이 없습니다.", "لا يوجد تشغيل مُستبدَل مسجّل."],
  shown: ["{n} shown of {total}", "{total}건 중 {n}건 표시", "عُرض {n} من {total}"],
  pending: ["Pending correction", "대기 중인 정정", "تصحيح معلّق"],
  noPending: ["No correction is pending.", "대기 중인 정정이 없습니다.", "لا يوجد تصحيح معلّق."],
  blockers: ["Runs that would make a correction refuse", "정정을 거부하게 만드는 실행", "التشغيلات التي تجعل التصحيح مرفوضًا"],
  blockersNote: [
    "A correction to a revision is refused while any run listed here has a higher revision.",
    "여기 표시된 실행 중 더 높은 개정의 실행이 있으면 그 개정으로의 정정은 거부됩니다.",
    "يُرفض التصحيح إلى نسخة ما دام أي تشغيل مُدرج هنا أعلى منها.",
  ],
  noBlockers: ["No blocking run is recorded now; the server rechecks when you send.", "지금 기록된 차단 실행이 없습니다. 보낼 때 서버가 다시 확인합니다.", "لا يوجد تشغيل مانع مسجّل الآن؛ يُعيد الخادم التحقق عند الإرسال."],
  history: ["Correction history", "정정 이력", "سجل التصحيحات"],
  noHistory: ["No correction is recorded.", "기록된 정정이 없습니다.", "لا يوجد تصحيح مسجّل."],
  colRun: ["Run", "실행", "التشغيل"],
  colRevision: ["Revision", "개정", "النسخة"],
  colReasons: ["Reasons", "사유", "الأسباب"],
  colCurrency: ["Currency", "통화", "العملة"],
  colState: ["State", "상태", "الحالة"],
  colVerdict: ["Verdict as recorded", "기록 당시 판정", "الحكم كما سُجِّل"],
  colChange: ["Change", "변경", "التغيير"],
  colPeople: ["Proposer and decider", "제안자와 결정자", "المقترِح ومتخذ القرار"],
  colVoided: ["Runs voided", "무효 처리된 실행", "التشغيلات المُلغاة"],
  colWhen: ["Proposed and decided", "제안·결정 시각", "وقت الاقتراح والقرار"],
  proposedAt: ["Proposed", "제안 시각", "وقت الاقتراح"],
  whenProposed: ["Proposed", "제안", "اقتُرح"],
  whenDecided: ["Decided", "결정", "تقرّر"],
  stateProposed: ["Proposed", "제안됨", "مقترَح"],
  stateApproved: ["Approved", "승인됨", "معتمَد"],
  stateClosed: ["Closed: the proposer lost the right", "종결: 제안자의 권한 상실", "مُغلق: فقد المقترِح الصلاحية"],
  approvedBy: ["approved by {who}", "승인자 {who}", "اعتمده {who}"],
  closedBy: ["closed when {who} tried to approve", "{who}의 승인 시도 때 종결", "أُغلق عندما حاول {who} الاعتماد"],
  none: ["None", "없음", "لا شيء"],
  proposedBy: ["Proposed by", "제안자", "اقترحه"],
} satisfies Record<string, W>;

export type DocumentKey = keyof typeof documentWords;
export const dc = (l: Locale, key: DocumentKey, values?: Record<string, string | number>) => (values ? fill(t(l, documentWords[key]), values) : t(l, documentWords[key]));
