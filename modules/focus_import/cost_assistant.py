from datetime import timedelta
from decimal import Decimal, localcontext
from http.client import HTTPConnection, HTTPException
import json
import re

from .charge_query import date, execute, validate
from .commitment_scenario import Scenario
from .first_read import Hold, require

FOCI = ("cost", "forecast", "commitments", "operations")


def choose_focus(question, signals):
    commitment = re.search(
        r"(?<![a-z0-9])(?:ri|sp|reserved instances?|savings? plans?)(?![a-z0-9])|약정|예약 인스턴스|خطط التوفير|المثيلات المحجوزة",
        question,
        re.I,
    )
    prompt = (
        f"Classify this user question: {question}\n"
        "Choose ONE letter only. A: current cost, service breakdown. "
        "B: future cost forecast 예측. C: RI SP savings plans reservations 약정. "
        "D: reduce waste or save money 절감. Answer:"
    )
    choice = select(prompt, signals, list("ABCD"))
    if not choice:
        return None
    return "commitments" if commitment else FOCI["ABCD".index(choice)]


def next_check(focus, signals):
    choices = ["rates"]
    if signals["dominantService"]:
        choices.append("concentration")
    if signals["trend"] in ("up", "down"):
        choices.append("change")
    if focus == "forecast":
        choices.append("baseline" if signals["forecastAvailable"] else "history")
    if focus == "commitments":
        choices.append("coverage")
    if focus == "operations":
        choices.append("utilization")
    return select(
        f"For {focus}, select the best next diagnostic given the evidence. "
        "Prefer coverage for commitment questions, utilization for operating savings, "
        "history or baseline for predictions, concentration or change for cost drivers. "
        "Available checks: " + ", ".join(choices),
        signals,
        choices,
    )


def select(prompt, signals, choices, *, cases=None):
    schema = {"type": "string", "enum": choices}
    if cases is not None:
        if not 1 <= len(cases) <= 48:
            return None
        schema = {"type": "object", "additionalProperties": False, "required": list(cases),
                  "properties": {k: {"type": "string", "enum": v} for k, v in cases.items()}}
    client = HTTPConnection("127.0.0.1", 11434, timeout=8)
    try:
        payload = dict(
            model="qwen3:0.6b",
            stream=False,
            think=False,
            options=dict(temperature=0, num_predict=20 if cases is None else 14 * len(cases) + 16),
            format=schema,
            prompt=prompt,
            system="Cost evidence: " + json.dumps(signals),
        )
        client.request(
            "POST",
            "/api/generate",
            json.dumps(payload),
            {"Content-Type": "application/json"},
        )
        response = client.getresponse()
        if response.status != 200:
            return None
        raw = response.read(8193)
        if len(raw) > 8192:
            return None
        body = json.loads(raw)
        if body["done"] is True and body["model"] == payload["model"]:
            focus = json.loads(body["response"])
            if cases is not None:
                if isinstance(focus, dict) and focus.keys() == cases.keys() and all(
                    focus[k] in allowed for k, allowed in cases.items()
                ):
                    return focus
                return None
            if focus in choices:
                return focus
    except (HTTPException, OSError, ValueError, KeyError, TypeError, RecursionError):
        pass
    finally:
        client.close()
    return None


def summarize(part, start, end):
    with localcontext() as ctx:
        ctx.prec = 100
        groups, days = part["groups"], part["buckets"]
        for rows in (groups, days):
            require(rows and all(x["coverage"] == "complete" for x in rows))
            require(sum(Decimal(x["sum"]) for x in rows) == Decimal(part["sum"]))
        positive = [x for x in groups if Decimal(x["sum"]) > 0]
        top = max(positive, key=lambda x: Decimal(x["sum"]), default=None)
        dominant = (
            top is not None
            and bool(top["key"][0])
            and Decimal(top["sum"]) * 2 >= sum(Decimal(x["sum"]) for x in positive)
        )
        full = (
            start == start.replace(hour=0, minute=0, second=0, microsecond=0)
            and end == start + timedelta(days=len(days))
            and all(
                date(x["start"]) == start + timedelta(days=i)
                for i, x in enumerate(days)
            )
        )
        amounts = [Decimal(x["sum"]) for x in days]
        change = amounts[-1] - amounts[0] if full and len(days) >= 2 else None
        forecast = None
        if full and len(days) >= 7 and min(amounts) >= 0:
            forecast = format(sum(amounts[-7:]), "f")
        signals = dict(
            dominantService=dominant,
            forecastAvailable=forecast is not None,
            trend=None
            if change is None
            else ("up" if change > 0 else "down" if change < 0 else "flat"),
        )
        return dict(
            top=top,
            change=None if change is None else format(change, "f"),
            nextSeven=forecast,
        ), signals


def question_topic(question):
    for pattern, intent in (
        (
            r"(?<![a-z0-9])(?:ri|sp)(?![a-z0-9])|savings? plans?|reserved instance|약정|예약|التزام|التوفير",
            "commitments",
        ),
        (r"forecast|predict|next|예측|예상|다음|توقع|المقبل", "forecast"),
        (
            r"save|saving|waste|reduce|절감|줄이|최적화|توفير|خفض",
            "operations",
        ),
    ):
        if re.search(pattern, question, re.I):
            return intent
    return "cost"


def private_intent(question):
    return {
        "cost": "Which service costs most?",
        "forecast": "Forecast next week",
        "operations": "How can I cut waste?",
        "commitments": "RI and Savings Plans?",
    }[question_topic(question)]


def analyze(part, start, end, question, scenario, private=True):
    answer, signals = summarize(part, start, end)
    answer["scenario"] = None
    if scenario:
        result = scenario.result()
        answer["scenario"] = result
        if "reason" not in result:
            for key in ("ri", "sp"):
                net = Decimal(result[key]["savings"])
                signals[key] = "saving" if net > 0 else "loss" if net < 0 else "even"
        else:
            signals["scenario"] = "insufficient"
    focus = choose_focus(
        private_intent(question) if private else question.strip(), signals
    )
    check = next_check(focus, signals) if focus else None
    return dict(answer, focus=focus, check=check)


def query_costs(schedule, request):
    if not isinstance(request, dict) or "assistant" not in request:
        return execute(schedule, request)
    q = request.copy()
    options = q.pop("assistant")
    require(
        isinstance(options, dict)
        and set(options) in ({"question"}, {"question", "scenario"})
    )
    question = options["question"]
    require(
        isinstance(question, str)
        and 0 < len(question) <= 300
        and question.strip()
        and question.isprintable()
    )
    try:
        start, end = validate(q)
        filters = q["filters"]
        require(
            q["time"]["basis"] == "receipt"
            and q["measure"] == "BilledCost"
            and q["groupBy"] == ["ServiceName"]
            and q["bucket"] == "day"
            and set(filters) == {"BillingMonth", "BillingCurrency"}
            and len(filters["BillingMonth"]) == len(filters["BillingCurrency"]) == 1
            and "tag" not in q
            and not q.get("limit")
            and "snapshot" in q
        )
    except (KeyError, ValueError, TypeError, OverflowError):
        raise Hold("invalid_query") from None
    scenario = None
    if "scenario" in options:
        require(q["connections"][0].split("--")[0] == "aws")
        scenario = Scenario(options["scenario"], start, end, filters["BillingMonth"][0])
    out = execute(schedule, q, scenario.observe) if scenario else execute(schedule, q)
    require(len(out["partitions"]) == len(out["releases"]) == 1)
    part = out["partitions"][0]
    require(
        part["kind"] == "supplier"
        and part["coverage"] == "complete"
        and part["unit"] == filters["BillingCurrency"][0]
    )
    answer = analyze(part, start, end, question, scenario, not schedule.demo)
    out = execute(schedule, q)
    out["assistant"] = dict(answer, month=filters["BillingMonth"][0])
    return out
