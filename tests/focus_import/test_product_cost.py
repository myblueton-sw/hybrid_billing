import base64
import gzip
from decimal import Decimal
from random import Random

import pytest

from modules.focus_import import cost_assistant
from modules.focus_import.first_read import Hold
from modules.focus_import.group_cost import uploaded
from modules.focus_import.product_cost import FIELDS, WINDOW, line


def source():
    return [
        ["AWS", "A", "R1", "DB", "SKU", "east", "Hours", "USD", start, end,
         "Standard", "10", "1.50", "15", "2", "1"]
        for start, end in WINDOW
    ]


def read(rows):
    raw = "".join(",".join(row) + "\n" for row in [FIELDS, *rows]).encode()
    return uploaded(dict(version="product-v1", question="forecast", csv=base64.b64encode(gzip.compress(raw)).decode()))


@pytest.fixture(autouse=True)
def offline(monkeypatch):
    monkeypatch.setattr(cost_assistant, "select", lambda *_: None)


def test_coverage_and_repricing():
    rows = source()
    rows[0][10:] = ["Committed", "10", "1", "10", "", ""]
    extra = [["GCP", "B", *r[2:]] for r in source()]
    r = read(list(reversed(rows + extra)))
    assert r["total"] == "2755" and r["assistant"]["focus"] is None
    a, b = r["streams"]
    assert a["coverageChange"] and a["covered"] == 1
    assert a["monthly"] == ["460", "465", "450"] and a["forecast"] == "105"
    assert Decimal(a["volume"]) == 91 * 3 and Decimal(a["rate"]) == 91 * 4
    assert Decimal(a["savings"]) == 91 * 7 and Decimal(b["savings"]) == 92 * 7
    assert r["assistant"]["nextSeven"] == "210"


@pytest.mark.parametrize("field,value", [(0,"X"),(7,"EUR"),(9,""),(10,"Committed"),(11,"-1"),(12,""),(13,"15.01"),(14,"11"),(15,"-1"),(15,"1e4"),(3,"=cmd")])
def test_invalid(field, value):
    rows = source()
    rows[1][field] = value
    with pytest.raises(Hold):
        read(rows)


def test_gaps_duplicates_and_mixed_identity():
    rows = source()
    for bad in [rows[:-1], rows + rows[:1], rows[1:] + rows[1:2], []]:
        with pytest.raises(Hold):
            read(bad)
    rows[1][1] = "B"
    with pytest.raises(Hold):
        read(rows)


def test_missing_vs_zero_and_loss():
    rows = source()
    rows[0][-1] = ""
    s = read(rows)["streams"][0]
    assert s["savings"] is None and s["rate"] is None and Decimal(s["volume"]) == 276
    rows[0][-2:] = ["", "0"]
    s = read(rows)["streams"][0]
    assert all(s[k] is None for k in ("volume", "rate", "savings"))
    for row in rows:
        row[-2:] = ["0", "2"]
    assert Decimal(read(rows)["streams"][0]["savings"]) == -460
    assert line(["Standard","1","0","0","0","0"])[:3] == (0,0,0)


def test_repricing_matches_residual_cost():
    for seed in range(100):
        rng = Random(seed)
        qty = rng.randint(1, 1000)
        remove = rng.randint(0, qty)
        price, alt = [Decimal(rng.randint(0, 10000))/1000 for _ in range(2)]
        cost, volume, rate, covered = line(["Standard", *map(str, (qty, price, qty*price, remove, alt))])
        assert not covered and cost-volume-rate == (qty-remove)*alt


def test_weekly_trend_and_holdout_are_calendar_aligned():
    from modules.focus_import.product_outlook import project

    tie = [Decimal(0)] * 92
    tie[1::7] = [Decimal(v) / 1000000 for v in (18,12,2,7,6,11,10,15,4,1,6,18,12)]
    assert project(tie, 31)[0] == Decimal("0.000010")
    history = [Decimal(100 + i // 7 + (i % 7) * 4) for i in range(123)]
    assert project(history[:92], 31) == history[92:]
    assert project(history[:62], 30) == history[62:92]
    history[88] += 100000
    assert project(history[:92], 31) == history[92:]
    assert project([Decimal(92-i) for i in range(92)], 31) == [0]*31
    rows = source()
    before = read(rows)["streams"][0]["outlook"]
    for row in rows[62:]:
        row[11:14] = ["20", "1.50", "30"]
    after = read(rows)["streams"][0]["outlook"]
    assert before["validation"] == after["validation"] == "450.000000"
    assert after["month"] == "2026-10" and after["validationMonth"] == "2026-09"
    assert len(after["daily"]) == 31 and Decimal(before["total"]) == 465


@pytest.mark.parametrize("provider,product,sku,region,plans", [
    ("AWS", "Amazon EC2", "AWS-0-01", "ap-northeast-2", {"EC2 RI", "Compute SP"}),
    ("Azure", "Virtual Machines", "Azure-0-01", "koreacentral", {"Reserved VM", "Azure SP"}),
    ("GCP", "Compute Engine", "GCP-0-01", "asia-northeast3", {"Resource CUD", "Flexible CUD"}),
    ("Alibaba", "Elastic Compute Service", "Alibaba-0-01", "ap-northeast-2", {"ECS RI", "ECS SP"}),
    ("OCI", "Compute", "OCI-0-01", "ap-seoul-1", {"Universal Credits"}),
    ("VMware", "vSphere Compute", "VMware-0-01", "seoul-dc1", {"VCF"}),
])
def test_portfolio_eligibility_and_sizing(provider, product, sku, region, plans):
    rows = source()
    for row in rows:
        row[:6] = [provider, "Construction", "HN-5-0-0", product, sku, region]
        row[11:14] = ["240", "1", "240"]
    def result():
        return read(rows)["streams"][0]["outlook"]
    report = result()
    assert {a["name"] for a in report["offers"]} == plans
    for offer in report["offers"]:
        cost = Decimal(offer["cost"])
        assert cost + Decimal(offer["saving"]) == Decimal(report["total"]) == 7440
        factor = 1 - Decimal(offer["discount"]) / 100
        if offer["unit"] == "instances":
            assert Decimal(offer["size"]) == 8 and cost == (2 + 8*factor)*744
        elif offer["unit"] == "budget":
            assert Decimal(offer["size"]) == 8*factor and cost == (2+8*factor)*744
        elif provider == "OCI":
            assert cost == 7440 * factor
        else:
            assert Decimal(offer["size"]) == 256 and cost == round(Decimal(256*420*31)/365,6)
            assert Decimal(offer["saving"]) < 0
    if provider == "VMware":
        other = [[*row[:2], "OTHER", *row[3:]] for row in rows]
        both = read(rows+other)["streams"]
        assert sum(len(s["outlook"]["offers"]) for s in both) == 1
        assert both[1]["outlook"]["reason"] == "inventory"
    rows[0][10:] = ["Committed", "240", "1", "240", "", ""]
    assert result()["reason"] == "covered" and not result()["offers"]
    rows[0][10:] = ["Standard", "240", "2", "480", "0", "1"]
    assert result()["reason"] == "basis"
    for row in rows:
        row[5] = "unmatched"
    assert result()["reason"] == "scope"


def test_idle_hours_and_unused_credit_can_create_losses():
    from modules.focus_import.product_outlook import offer

    daily = [Decimal(0)]*30 + [Decimal(7440)]
    for name in ("EC2 RI", "Compute SP"):
        plan = offer(name, 25, daily, Decimal(1), "Amazon EC2")
        assert Decimal(plan["cost"]) == 6*744 + (7440-8*24)
        assert Decimal(plan["saving"]) < 0
    plan = offer("Universal Credits", 18, [Decimal(1)]*31, Decimal(1), "Compute")
    assert Decimal(plan["cost"]) == round(Decimal(60000*31)/365,6)


def test_monthly_effects_and_private_checks(monkeypatch):
    rows = source()
    for row in rows[62:]:
        row[11:14] = ["12", "2", "24"]
    seen = []

    def choose(prompt, signals, choices, **options):
        if options:
            seen.append(signals)
            assert len(options["cases"]) == 1
            return {"0":"A"}
        return choices[0]

    monkeypatch.setattr(cost_assistant, "select", choose)
    stream = read(rows)["streams"][0]
    assert stream["quantityEffects"] == ["0.000000", "75.000000"]
    assert stream["diagnostic"] == "rate"
    assert seen == [{"focus": "cost", "cases": {"0": {"A": "rate", "B": "usage", "C": "error"}}}]
    assert Decimal(stream["monthly"][2]) - Decimal(stream["monthly"][1]) - Decimal(stream["quantityEffects"][1]) == 180


@pytest.mark.parametrize("actual,predicted,flag", [("0","0",False), ("0","90",False), ("100","90",True), ("100","109.99",False)])
def test_diagnostic_error_threshold(actual, predicted, flag):
    from modules.focus_import.product_diagnostics import profile

    row = read(source())["streams"][0]
    row["monthly"][2] = actual
    row["outlook"]["validation"] = predicted
    assert ("error" in profile(row)) == flag
    assert "diagnostic" not in row


@pytest.mark.parametrize("unit,check", [("instances","idle"), ("budget","idle"), ("annual","credits"), ("cores","inventory")])
def test_risk_matches_offer_unit(unit, check):
    from modules.focus_import.product_diagnostics import profile

    row = read(source())["streams"][0]
    row["outlook"].update(validation="0", offers=[dict(unit=unit, saving="1")])
    assert profile(row) == ("usage","error",check)


def test_middle_priority_is_selectable(monkeypatch):
    from modules.focus_import.product_diagnostics import diagnose

    row = read(source())["streams"][0]
    row["outlook"].update(validation="0", offers=[dict(unit="budget", saving="1")])

    def choose(prompt, signals, choices, *, cases):
        assert cases == {"0": ["A", "B", "C"]}
        assert signals["cases"]["0"]["B"] == "error"
        return {"0": "B"}

    monkeypatch.setattr(cost_assistant, "select", choose)
    diagnose([row], "cost")
    assert row["diagnostic"] == "error"


@pytest.mark.parametrize("question,ranking", [
    ("다음 달 비용 예측", "forecast"),
    ("التكلفة المتوقعة للشهر المقبل", "forecast"),
    ("Which product changed?", "cost"),
    ("약정별 절감액", "commitments"),
    ("How can I save?", "operations"),
])
def test_offline_ranking_is_not_a_model_result(question, ranking):
    from modules.focus_import.product_cost import products

    raw = "".join(",".join(row) + "\n" for row in [FIELDS, *source()]).encode()
    report = products(raw, question)
    assert report["ranking"] == ranking
    assert report["assistant"]["focus"] is report["assistant"]["check"] is None
    assert "diagnostic" not in report["streams"][0]


def test_product_deadline_includes_queue_and_return_reserve(monkeypatch):
    from modules.focus_import import product_inference as inference

    monkeypatch.setattr(inference.time, "time", lambda: 100)
    for value, want in [("124000", 12), ("104500", 2.5), ("102000", 0), ("bad", 0)]:
        monkeypatch.setenv("HB_PRODUCT_DEADLINE_MS", value)
        assert inference.remaining() == want
    monkeypatch.setattr(inference, "choose_focus", lambda *_: pytest.fail("expired"))
    assert read(source())["ranking"] == "forecast"


def test_late_model_response_never_mutates_report(monkeypatch):
    from threading import Event
    from modules.focus_import import product_inference as inference

    started, release, ended = Event(), Event(), Event()

    def late(rows, focus):
        started.set()
        release.wait(3)
        rows[0]["diagnostic"] = "usage"
        ended.set()

    monkeypatch.setattr(inference, "remaining", lambda: 0.25)
    monkeypatch.setattr(inference, "choose_focus", lambda *_: "forecast")
    monkeypatch.setattr(inference, "next_check", lambda *_: "baseline")
    monkeypatch.setattr(inference, "diagnose", late)
    try:
        report = read(source())
        assert started.is_set() and not ended.is_set()
    finally:
        release.set()
    assert ended.wait(2)
    assert report["assistant"]["focus"] is None
    assert report["ranking"] == "forecast"
    assert Decimal(report["total"]) == Decimal("1380.00")
    assert "diagnostic" not in report["streams"][0]


def test_completed_but_late_model_result_is_discarded(monkeypatch):
    from types import SimpleNamespace
    from modules.focus_import import product_inference as inference

    clock = [0.0]

    def overrun(rows, focus):
        rows[0]["diagnostic"] = "usage"
        clock[0] = 2.0

    monkeypatch.setattr(inference, "remaining", lambda: 1.0)
    monkeypatch.setattr(inference, "time", SimpleNamespace(monotonic=lambda: clock[0]))
    monkeypatch.setattr(inference, "Thread", lambda target, daemon: SimpleNamespace(start=target))
    monkeypatch.setattr(inference, "choose_focus", lambda *_: "cost")
    monkeypatch.setattr(inference, "next_check", lambda *_: "change")
    monkeypatch.setattr(inference, "diagnose", overrun)
    report = read(source())
    assert clock[0] == 2.0
    assert report["assistant"]["focus"] is report["assistant"]["check"] is None
    assert report["ranking"] == "forecast"
    assert "diagnostic" not in report["streams"][0]
