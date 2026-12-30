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
