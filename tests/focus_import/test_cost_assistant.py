from datetime import timedelta
from decimal import Decimal
from random import Random

import pytest

from modules.focus_import import cost_assistant as assistant
from modules.focus_import.charge_query import date, execute
from modules.focus_import.first_read import Hold
from test_charge_query import collect, query, source


def pinned(s):
    release = execute(s, query())["releases"][0]
    q = query(
        revision=release["revision"],
        window=release["start"],
        time={
            "basis": "receipt",
            "zone": "UTC",
            "from": release["start"],
            "until": release["end"],
        },
        bucket="day",
        filters={"BillingMonth": [""], "BillingCurrency": ["USD"]},
    )
    return dict(
        q, snapshot=execute(s, q)["snapshot"], assistant={"question": "Forecast?"}
    )


def test_verified_source(tmp_path, monkeypatch):
    s = collect(
        tmp_path, [source(), source(BilledCost="-0.001"), source(BillingCurrency="EUR")]
    )
    q = pinned(s)
    seen = []
    monkeypatch.setattr(assistant, "next_check", lambda *args: None)
    monkeypatch.setattr(
        assistant, "choose_focus", lambda *args: seen.append(args) or "forecast"
    )
    result = assistant.query_costs(s, q)
    assert result["partitions"][0]["sum"] == "9.999"
    a = result["assistant"]
    assert a["scenario"] is None
    assert a["top"]["sum"] == "9.999"
    assert a["focus"] == "forecast" and a["nextSeven"] is a["change"] is None
    assert seen == [
        ("Forecast?", dict(dominantService=True, trend=None, forecastAvailable=False))
    ]
    for change in [
        dict(assistant={"question": x}) for x in ("", " ", "x" * 301, "a\nb", None)
    ] + [
        dict(assistant={"question": "test", "action": "buy"}),
        dict(snapshot="old"),
        dict(revision=1),
        dict(connections=["cloudflare", "cloudflare"]),
        dict(connections=["foreign"]),
        dict(measure="EffectiveCost"),
        dict(limit=1),
        dict(bucket="month"),
        dict(filters={"BillingCurrency": ["USD", "EUR"], "BillingMonth": [""]}),
    ]:
        with pytest.raises(Hold):
            assistant.query_costs(s, q | change)
    assert len(seen) == 1
    plain = query()
    assert assistant.query_costs(s, plain) == execute(s, plain)


def test_change_during_inference(tmp_path, monkeypatch):
    s = collect(tmp_path, [source()])
    q = pinned(s)

    def change(*args):
        s.db.execute("DELETE FROM cost_inputs")

    monkeypatch.setattr(assistant, "choose_focus", change)
    with pytest.raises(Hold):
        assistant.query_costs(s, q)


def test_non_demo(monkeypatch):
    class Private:
        demo = False

    prompts = []
    monkeypatch.setattr(assistant, "select", lambda *args: prompts.append(args))
    part, start, end = evidence(["1"] * 7)
    monkeypatch.setattr(
        assistant, "execute", lambda *args: dict(releases=[{}], partitions=[part])
    )
    q = query(
        bucket="day",
        revision=1,
        window="w",
        snapshot="s",
        assistant={"question": "private-marker cost"},
        time={
            "basis": "receipt",
            "zone": "UTC",
            "from": start.isoformat(),
            "until": end.isoformat(),
        },
        filters={"BillingCurrency": ["USD"], "BillingMonth": ["2026-01"]},
    )
    assert assistant.query_costs(Private(), q)["assistant"]["focus"] is None
    assert prompts and "private-marker" not in str(prompts)


def evidence(values):
    start = date("2026-01-01")
    buckets = [
        dict(
            start=(start + timedelta(days=i)).date().isoformat(),
            sum=x,
            coverage="complete",
        )
        for i, x in enumerate(values)
    ]
    total = str(sum(map(Decimal, values)))
    return (
        dict(
            unit="USD",
            kind="supplier",
            coverage="complete",
            sum=total,
            groups=[dict(key=["A"], sum=total, coverage="complete")],
            buckets=buckets,
        ),
        start,
        start + timedelta(days=len(values)),
    )


def test_net_cost_scenario():
    for seed in range(100):
        rng = Random(seed)
        values = [str(Decimal(rng.randrange(10**14)).scaleb(-8)) for _ in range(9)]
        a, flags = assistant.summarize(*evidence(values))
        assert Decimal(a["nextSeven"]) == sum(map(Decimal, values[-7:]))
        assert Decimal(a["change"]) == Decimal(values[-1]) - Decimal(values[0])
        assert flags["forecastAvailable"]
    for values in [["1"] * 6, ["-1"] + ["1"] * 6]:
        assert assistant.summarize(*evidence(values))[0]["nextSeven"] is None
    p, start, end = evidence(["0"] * 7)
    assert assistant.summarize(p, start, end)[0]["nextSeven"] == "0"
    p["buckets"][0]["start"] = "2025-12-31"
    assert assistant.summarize(p, start, end)[0]["nextSeven"] is None
    p["sum"] = "2"
    with pytest.raises(Hold):
        assistant.summarize(p, start, end)


@pytest.mark.parametrize(
    "raw,expected",
    [
        (b"bad", None),
        (b"x" * 8193, None),
        (b'{"model":"qwen3:0.6b","done":true,"response":"123"}', None),
        (b'{"model":"qwen3:0.6b","done":true,"response":"\\"A\\""}', "cost"),
    ],
)
def test_model_boundary(monkeypatch, raw, expected):
    class Local:
        status = 200

        def __init__(self, host, port, timeout):
            assert (host, port, timeout) == ("127.0.0.1", 11434, 8)

        def request(self, *args):
            assert args[1] == "/api/generate"

        def getresponse(self):
            return self

        def read(self, n):
            return raw[:n]

        def close(self):
            pass

    monkeypatch.setattr(assistant, "HTTPConnection", Local)
    assert assistant.choose_focus("cost", {}) == expected
    assert assistant.choose_focus("RI savings plans", {}) == (
        "commitments" if expected else None
    )

    assert assistant.choose_focus("RI로 줄이면?", {}) == (
        "commitments" if expected else None
    )
    assert assistant.choose_focus("price", {}) == expected
    assert (
        assistant.next_check(
            "cost", dict(dominantService=False, forecastAvailable=False, trend=None)
        )
        is None
    )

    def timeout(*args):
        raise TimeoutError()

    monkeypatch.setattr(Local, "request", timeout)
    assert assistant.choose_focus("cost", {}) is None


def test_check_evidence(monkeypatch):
    def inspect(prompt, signals, choices):
        return tuple(choices)

    monkeypatch.setattr(assistant, "select", inspect)
    flags = dict(dominantService=True, forecastAvailable=True, trend="up")
    assert assistant.next_check("commitments", flags) == (
        "rates",
        "concentration",
        "change",
        "coverage",
    )
    sparse = dict(dominantService=False, forecastAvailable=False, trend=None)
    assert assistant.next_check("operations", sparse) == (
        "rates",
        "utilization",
    )
    assert assistant.next_check("forecast", sparse) == ("rates", "history")


@pytest.mark.parametrize("response,expected", [({"0":"error"}, {"0":"error"}), ({"0":"credits"}, None), ([], None), ("idle", None), ({"1":"usage"}, None)])
def test_batch_reply_closed(monkeypatch, response, expected):
    import json

    class Local:
        status = 200

        def request(self, *args):
            assert json.loads(args[2])["format"]["required"] == ["0"]

        def getresponse(self):
            return self

        def read(self, n):
            return json.dumps(dict(model="qwen3:0.6b", done=True, response=json.dumps(response))).encode()

        def close(self):
            pass

    monkeypatch.setattr(assistant, "HTTPConnection", lambda *a, **k: Local())
    assert assistant.select("test", {"focus":"forecast"}, [], cases={"0":["usage","error","idle"]}) == expected
