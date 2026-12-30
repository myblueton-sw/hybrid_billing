import base64
from datetime import timedelta
from decimal import Decimal
import gzip
import io
from random import Random

import pytest

from modules.focus_import.charge_model import Charge
from modules.focus_import.commitment_scenario import Scenario
from modules.focus_import.first_read import Hold
from modules.focus_import.group_cost import START, SKU, REGION, uploaded
from modules.focus_import import cost_assistant
from tools.group_cost_csv import generate

OFFER = dict(
    sku=SKU,
    region=REGION,
    count="2900",
    years="1",
    ri="0.62",
    sp="0.71",
    confirmed=True,
)


@pytest.fixture(scope="module")
def raw():
    output = io.StringIO()
    generate(output)
    return output.getvalue().encode()


def request(body):
    return dict(
        csv=base64.b64encode(gzip.compress(body, compresslevel=1)).decode(),
        question="private-marker RI로 절감",
        scenario=OFFER,
    )


def test_three_month_upload(raw, monkeypatch):
    calls = []
    monkeypatch.setattr(cost_assistant, "select", lambda *args: calls.append(args))
    data = uploaded(request(raw))
    assert data["summary"]["rows"] == 23000
    assert data["summary"]["monthly"] == [
        "3127990.0800",
        "3238419.8400",
        "3433976.6400",
    ]
    assert data["summary"]["total"] == "9800386.5600"
    a = data["assistant"]
    assert a["focus"] is None and a["nextSeven"] == "766102.0800"
    s = a["scenario"]
    assert s["hours"] == 2208 and s["unused"] == "170349"
    assert s["baseline"] == "7032258.24" and s["avoided"] == "5983536.96"
    assert s["ri"]["savings"] == "2013552.96" and s["sp"]["savings"] == "1437264.96"
    assert calls and all(
        x not in str(calls)
        for x in ("private-marker", SKU, REGION, "2013552", "2900", "Electronics")
    )
    for k in ("ri", "sp"):
        assert Decimal(s[k]["cost"]) + Decimal(s[k]["savings"]) == Decimal(
            s["baseline"]
        )


def test_reject_corrupt_source(raw):
    header, first, rest = raw.split(b"\r\n", 2)
    for bad in [
        header + b"\r\n" + rest,
        header + b"\r\n" + first + b"\r\n" + first + b"\r\n" + rest,
        raw.replace(b"USD", b"EUR", 1),
        raw.replace(b"0.96", b"1.96", 1),
        raw.replace(b"HN-01", b"HN-06", 1),
        raw[:-120],
        b"x" * (12 * 1024 * 1024 + 1),
    ]:
        with pytest.raises(Hold):
            uploaded(request(bad))


def line(index, quantity, **changes):
    lo = START + timedelta(hours=index)
    row = (
        dict(
            SkuId=SKU,
            SubAccountId="scope-1",
            RegionId=REGION,
            ServiceName="Amazon EC2",
            ServiceCategory="Compute",
            PricingCategory="Standard",
            ChargeCategory="Usage",
            PricingUnit="Hours",
            PricingQuantity=str(quantity),
            BilledCost=str(Decimal(str(quantity)) * 2),
            BillingCurrency="USD",
            ChargePeriodStart=lo.isoformat(),
            ChargePeriodEnd=(lo + timedelta(hours=1)).isoformat(),
        )
        | changes
    )
    return Charge("aws", row, index), row


def test_hourly_and_idle():
    for seed in range(100):
        rng = Random(seed)
        model = Scenario(
            OFFER | dict(count="2", ri="1", sp="1.50"),
            START,
            START + timedelta(days=1),
            "2026-07",
        )
        avoided = 0
        for hour in range(24):
            units = rng.randint(0, 6)
            for _ in range(units):
                model.observe(*line(hour, 1))
            model.observe(*line(hour, 5, CommitmentDiscountId="covered"))
            avoided += min(2, units) * 2
        result = model.result()
        assert Decimal(result["ri"]["savings"]) == avoided - 48
        assert Decimal(result["sp"]["savings"]) == avoided - 72
    model = Scenario(OFFER, START, START + timedelta(days=1), "2026-07")
    model.observe(*line(0, "0.5"))
    assert Decimal(model.result()["ri"]["savings"]) == 1 - 24 * 1798


def test_evidence_refusals():
    for change in (
        dict(confirmed=False),
        dict(ri="1e-3"),
        dict(sp="0"),
        dict(count="0"),
        dict(years="5"),
        dict(sp="NaN"),
    ):
        with pytest.raises(Hold):
            Scenario(OFFER | change, START, START + timedelta(days=1), "2026-07")
    for change in (
        dict(ServiceName="Other"),
        dict(PricingUnit="GB"),
        dict(ChargeClass="Correction"),
        dict(ChargePeriodEnd="2026-07-02T00:00:00Z"),
        dict(PricingCategory="Committed"),
    ):
        model = Scenario(OFFER, START, START + timedelta(days=1), "2026-07")
        model.observe(*line(0, 2, **change))
        assert "reason" in model.result()


def test_native_receipt(tmp_path, monkeypatch):
    from types import SimpleNamespace
    from unittest.mock import patch

    import boto3
    from test_scheduled_connections import (
        config,
        approve,
        Schedule,
        request as native,
        SampleRead,
        canonical,
        rows,
        START as first,
        END as end,
    )
    from modules.focus_import.charge_query import execute
    from modules.focus_import.cost_assistant import query_costs

    base = tmp_path / "data"
    base.mkdir(mode=0o700)
    c = config("aws")
    c.update(
        account="123456789012",
        exportArn="arn:aws:bcm-data-exports:us-east-1:123456789012:export/sales-123",
        awsExport="sales",
        prefix="cost/sales/data/billing_period=2026-02/",
    )
    key = "aws--ops"
    approve(base, key, c)
    schedule = Schedule(native(base, "aws"))
    part = c["prefix"] + "sales-00001.csv.gz"
    doc = dict(
        exportArn=c["exportArn"],
        executionId="current",
        dataFiles=["s3://sample/" + part],
        additionalInfo={"rowCount": 2},
    )
    data = rows(SimpleNamespace(account=c["account"]))
    for i, r in enumerate(data):
        r.update(
            ChargePeriodEnd="2026-02-01T01:00:00Z",
            ServiceCategory="Compute",
            ServiceName="Amazon EC2",
            PricingCategory="Standard",
            PricingUnit="Hours",
            SkuId=SKU,
            SubAccountId=c["account"],
            RegionId=REGION,
            ChargeCategory="Usage",
            PricingQuantity="200",
            BilledCost="200",
            CommitmentDiscountId="already-covered" if i else "",
        )
    payload = gzip.compress(SampleRead.csv(SimpleNamespace(rows=data)))

    def get(Bucket, Key):
        body = payload if Key == part else canonical(doc)
        return {"Body": io.BytesIO(body), "ContentLength": len(body)}

    with patch.object(boto3, "Session") as session:
        client = session.return_value.client.return_value
        client.get_caller_identity.return_value = {
            "Account": c["account"],
            "Arn": c["principal"],
        }
        client.get_object.side_effect = get
        schedule.tick()
    assert schedule.get(key)["status"] == "success"
    record = schedule.costs()["entries"][0]
    q = dict(
        view="supplier",
        connections=[key],
        revision=record["revision"],
        window=first,
        time={"basis": "receipt", "zone": "UTC", "from": first, "until": end},
        measure="BilledCost",
        filters=dict(BillingMonth=["2026-02"], BillingCurrency=["USD"]),
        groupBy=["ServiceName"],
        bucket="day",
    )
    out = execute(schedule, q)
    calls = []
    monkeypatch.setattr(
        cost_assistant, "select", lambda *args: calls.append(args) or args[2][0]
    )
    a = query_costs(
        schedule,
        q
        | dict(
            snapshot=out["snapshot"],
            assistant=dict(
                question="private-text RI", scenario=OFFER | dict(count="1")
            ),
        ),
    )["assistant"]
    assert a["scenario"]["baseline"] == "200"
    assert a["scenario"]["ri"]["savings"] == "-415.64"
    assert a["focus"] == "commitments" and len(calls) == 2
    assert "private-text" not in str(calls) and SKU not in str(calls)


def test_no_cross_account_sharing():
    for other in ("scope-2", None, ""):
        model = Scenario(OFFER, START, START + timedelta(days=1), "2026-07")
        model.observe(*line(0, 1))
        model.observe(*line(1, 1, SubAccountId=other))
        assert model.result()["reason"] == "evidence"
