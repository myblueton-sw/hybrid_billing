import hashlib
import http.client
import json
import math
import os
from pathlib import Path
import re
import subprocess
import sys
import time
import urllib.error
import urllib.request


ROOT = Path(__file__).resolve().parents[1]
ENDPOINT = "https://api.typesafe.ai/v1/systemone"
SERVICE = "hybrid_billing.jev"
ACCOUNT = "hybrid_billing"
SIGNALS = {
    "database": r"\b(sql|database|schema|migration|ddl|rls|index)\b|데이터베이스|스키마|마이그레이션|인덱스",
    "security": r"\b(auth|security|tenant|rbac|credential|secret|permission)\b|보안|인증|권한|테넌트|비밀",
    "billing": r"\b(billing|invoice|payment|refund|ledger|currency|rounding|settlement)\b|빌링|청구|결제|환불|원장|정산|통화|반올림",
    "architecture": r"\b(architecture|design|contract|adr)\b|아키텍처|설계|계약",
    "interface": r"\b(ui|ux|frontend|screen|dashboard|accessibility)\b|화면|디자인|접근성|사용성",
    "review": r"\b(review|audit|inspect)\b|리뷰|검토|점검",
    "verification": r"\b(test|qa|verify|verification|regression)\b|테스트|검증|회귀",
    "planning": r"\b(plan|requirement|scope|backlog|priority)\b|계획|기획|요구사항|우선순위",
    "implementation": r"\b(implement|fix|bug|build|create|refactor)\b|구현|수정|버그|개발|만들",
    "environment": r"\b(skill|subagent|hook|setup|jev|rule)\b|스킬|서브에이전트|훅|환경|규칙|설정",
    "debugging": r"\b(debug|debugging|bug|failure|root.cause)\b|디버깅|버그|실패|원인",
    "properties": r"\b(property.based|invariant|idempotence|hypothesis|fast.check)\b|속성 기반|불변식|멱등",
    "documentation": r"\b(documentation|docs|runbook|okf|handoff)\b|문서|인수인계",
}
SKILLS = {
    "pm": "Product scope, requirements and acceptance criteria",
    "planner": "Work sequencing, environment setup and delegation",
    "architect": "Architecture, boundaries and contracts",
    "review": "Independent correctness and security review",
    "qa": "Tests, verification and regression investigation",
    "dba": "Database schema, migrations and query review",
    "ui-ux": "User interfaces, comprehension and accessibility",
    "systematic-debugging": "Reproduce failures, trace root causes and test hypotheses",
    "property-based-testing": "Test invariants across generated inputs, including numeric contracts",
    "tech-writer": "OKF documentation and consistency with implementation",
    "none": "No specialist needed or insufficient information",
}
LEVELS = {
    "standard": "Small, reversible work with focused verification",
    "enhanced": "Money, tenant isolation, security, database or cross-domain changes",
    "uncertain": "Insufficient information; root agent must inspect the task",
}


class JevError(Exception):
    pass


class NoRedirect(urllib.request.HTTPRedirectHandler):
    def redirect_request(self, req, fp, code, msg, headers, newurl):
        raise JevError("redirect_refused")


def key():
    value = os.environ.get("TYPESAFE_API_KEY") or os.environ.get("JEV_API_KEY")
    if value:
        return value
    try:
        result = subprocess.run(
            ["/usr/bin/security", "find-generic-password", "-s", SERVICE, "-a", ACCOUNT, "-w"],
            capture_output=True, text=True, timeout=2,
        )
        if result.returncode == 0 and result.stdout.strip():
            return result.stdout.strip()
    except (OSError, subprocess.TimeoutExpired):
        pass
    raise JevError("credential_unavailable")


def state_for(prompt):
    return {"signals": {name: bool(re.search(pattern, prompt, re.I)) for name, pattern in SIGNALS.items()}}


def payload_for(state):
    return {
        "model": "jev-latest",
        "state": state,
        "questions": {
            "skill": {"type": "choice", "instructions": "Select the most relevant coding-workflow skill from the task signals. If none are informative choose none.", "criteria": SKILLS},
            "review_level": {"type": "choice", "instructions": "Select review depth. Billing, security or database signals require enhanced review. These signals are incomplete; do not infer approval.", "criteria": LEVELS},
        },
    }


def unit_number(value):
    return type(value) in (int, float) and 0 <= value <= 1 and math.isfinite(value)


def validate_response(data):
    if not isinstance(data, dict) or not isinstance(data.get("answers"), dict):
        raise JevError("invalid_response")
    clean = {}
    for name, options in (("skill", SKILLS), ("review_level", LEVELS)):
        answer = data["answers"].get(name)
        if not isinstance(answer, dict) or answer.get("type") != "choice":
            raise JevError("invalid_response")
        choice = answer.get("choice")
        confidence = answer.get("confidence")
        probabilities = answer.get("probabilities")
        if not isinstance(choice, str) or choice not in options or not unit_number(confidence):
            raise JevError("invalid_response")
        if not isinstance(probabilities, dict) or set(probabilities) != set(options):
            raise JevError("invalid_response")
        if not all(unit_number(v) for v in probabilities.values()) or abs(sum(probabilities.values()) - 1) > 0.02:
            raise JevError("invalid_response")
        clean[name] = {"choice": choice, "confidence": confidence}
    model = data.get("model")
    if not isinstance(model, str) or not re.fullmatch(r"jev-[a-zA-Z0-9._-]{1,64}", model):
        raise JevError("invalid_response")
    return {"model": model, "answers": clean}


def evaluate(state):
    body = json.dumps(payload_for(state)).encode()
    request = urllib.request.Request(ENDPOINT, data=body, headers={
        "Authorization": "Bearer " + key(), "Content-Type": "application/json",
    })
    opener = urllib.request.build_opener(urllib.request.ProxyHandler({}), NoRedirect())
    try:
        with opener.open(request, timeout=4) as response:
            raw = response.read(65537)
        if len(raw) > 65536:
            raise JevError("response_too_large")
        return validate_response(json.loads(raw))
    except urllib.error.HTTPError as exc:
        exc.close()
        raise JevError("http_" + str(exc.code)) from None
    except (urllib.error.URLError, TimeoutError, OSError, http.client.HTTPException):
        raise JevError("network_unavailable") from None
    except (ValueError, TypeError):
        raise JevError("invalid_response") from None


def audit(event, record):
    directory = ROOT / ".local" / "jev"
    directory.mkdir(parents=True, exist_ok=True, mode=0o700)
    identity = hashlib.sha256(str(event.get("session_id", "manual")).encode()).hexdigest()[:16]
    record = dict(record, timestamp=int(time.time()), event=event.get("hook_event_name"))
    fd = os.open(directory / (identity + ".jsonl"), os.O_WRONLY | os.O_APPEND | os.O_CREAT, 0o600)
    with os.fdopen(fd, "w") as stream:
        stream.write(json.dumps(record, ensure_ascii=False) + "\n")


def handle(event):
    name = event.get("hook_event_name")
    if name not in ("SessionStart", "SubagentStart", "UserPromptSubmit"):
        return {}
    context = "Read AGENTS.md and its relevant .agents/rules before acting. Apply task-assignment.md to choose owners and necessary independent reviewers. JEV is advisory, never authorization."
    record = {"status": "local_context"}
    if name == "SubagentStart":
        context += " Use .agents/skills/order-brief/SKILL.md; respect assigned file ownership; report PASS/FAIL/UNVERIFIED with evidence."
    if name == "UserPromptSubmit":
        prompt = event.get("prompt")
        if not isinstance(prompt, str) or not prompt.strip():
            return {}
        state = state_for(prompt[:100000])
        started = time.monotonic()
        try:
            result = evaluate(state)
            record = dict(result, status="live", elapsed_ms=round((time.monotonic() - started) * 1000))
            choice = result["answers"]["skill"]
            level = result["answers"]["review_level"]
            context += " JEV recommendation: " + json.dumps(result, ensure_ascii=False) + "."
            if choice["choice"] != "none" and choice["confidence"] >= 0.75:
                context += f" Inspect .agents/skills/{choice['choice']}/SKILL.md if relevant to the actual request."
            else:
                context += " Select skills using the actual request; JEV skill confidence is insufficient or no skill was selected."
            if level["confidence"] < 0.75:
                context += " Review depth is uncertain; root agent must determine it from evidence."
        except JevError as exc:
            record = {"status": "fallback", "reason": str(exc)}
            context += " JEV unavailable (" + str(exc) + "); use repository rules and root-agent triage. Do not report a JEV verdict."
        if any(state["signals"][name] for name in ("billing", "security", "database")):
            context += " Local rule: money/security/database signals require the relevant specialist review regardless of JEV's recommendation."
    try:
        audit(event, record)
    except OSError:
        context += " Local hook audit could not be written."
    return {"hookSpecificOutput": {"hookEventName": name, "additionalContext": context}}


def main():
    try:
        event = json.load(sys.stdin)
        if not isinstance(event, dict):
            raise ValueError()
        print(json.dumps(handle(event), ensure_ascii=False))
    except (ValueError, TypeError):
        print(json.dumps({"systemMessage": "JEV hook received invalid input; use repository rules."}))


if __name__ == "__main__":
    main()
