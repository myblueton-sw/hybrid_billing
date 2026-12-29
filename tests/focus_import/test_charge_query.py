import csv
import random
from decimal import Decimal
from pathlib import Path

import pytest

from modules.focus_import.charge_model import Charge, FIELDS, PROFILES, EVIDENCE
from modules.focus_import.charge_query import execute
from modules.focus_import.first_read import Hold, canonical, decode
from modules.focus_import.schedule import Schedule


def query(**changes):
    return dict(
        dict(
            view="supplier",
            time={
                "basis": "charge_start",
                "from": "2026-01-01",
                "until": "2026-02-01",
                "zone": "UTC",
            },
            connections=["cloudflare"],
            bucket="month",
            groupBy=["ServiceName"],
            measure="BilledCost",
        ),
        **changes,
    )


def source(**values):
    return dict(
        dict(
            BillingAccountId="demo-cloudflare-01",
            BillingCurrency="USD",
            ChargePeriodStart="2026-01-01T00:00:00Z",
            ChargePeriodEnd="2026-01-02T00:00:00Z",
            BilledCost="10",
            EffectiveCost="7",
            x_ProductFamilyName="Workers",
            Tags={"team": "analytics"},
            CredentialId="hidden",
            PrincipalId="hidden",
        ),
        **values,
    )


def collect(path, rows):
    s = Schedule(
        dict(
            demo=True,
            workspace="sample-workspace",
            primary="",
            data=str(path),
            catalog={"cloudflare": "daily"},
            rows={"cloudflare": rows},
        )
    )
    s.change("cloudflare", "start", 0, s.view()["items"][0]["pin"])
    s.tick()
    assert s.get("cloudflare")["status"] == "success"
    return s


def test_evidence_matrix():
    with (
        Path(__file__).parents[2] / "docs/features/HYB-538/response-keys.csv"
    ).open() as f:
        rows = list(csv.DictReader(f))
    assert (
        len(rows) == 225
        and set(rows[0].keys()) - set(list(rows[0])[:8]) == PROFILES.keys()
    )
    assert {
        x["Source key"] for x in rows if x["Standard versions"] != "other"
    } == FIELDS.keys()
    for p in PROFILES:
        assert EVIDENCE[p] == {
            x["Source key"]: x[p].split("/")[0]
            for x in rows
            if not x[p].startswith("-")
        }


def test_basis_trace_and_replay(tmp_path):
    s = collect(
        tmp_path,
        [
            source(),
            source(
                x_ProductFamilyName="R2",
                BilledCost="-2",
                EffectiveCost="-1",
                ChargeClass="Correction",
            ),
        ],
    )
    r = execute(s, query(limit=1))
    assert r["partitions"][0]["sum"] == "8"
    assert [i["sum"] for i in r["partitions"][0]["groups"]] == ["10", "-2"]
    assert r["details"][0]["mapped"]["ServiceName"] == "x_ProductFamilyName"
    assert b"hidden" not in canonical(r)
    assert execute(s, query(limit=1, snapshot=r["snapshot"])) == r
    assert execute(s, query(measure="EffectiveCost"))["partitions"][0]["sum"] == "6"
    assert (
        execute(
            s, query(filters={"ServiceName": ["R2"], "BillingCurrency": ["USD", "EUR"]})
        )["partitions"][0]["sum"]
        == "-2"
    )
    assert execute(s, query(filters={"ChargeClass": ["Usage"]}))["partitions"] == []
    assert execute(s, query(measure="ListCost"))["partitions"][0]["sum"] is None
    for opt in [
        dict(snapshot=r["snapshot"], bucket="day"),
        dict(connections=["foreign"]),
        dict(connections=[]),
        dict(workspace="other"),
        dict(groupBy=["PrincipalId"]),
        dict(measure="ListUnitPrice"),
        dict(tag={"namespace": "", "key": "secret", "values": ["x"]}),
        dict(limit=101),
        dict(revision=9, window="2026-01-01T00:00:00Z"),
    ]:
        with pytest.raises(Hold):
            execute(s, query(**opt))
    key, pin, rev, buf = s.db.execute("SELECT * FROM receipts").fetchone()
    record = decode(buf)
    record["detail"]["normalized"] = "0" * 64
    s.db.execute("UPDATE receipts SET body=?", (canonical(record),))
    with pytest.raises(Hold, match="conflict"):
        execute(s, query())
    del record["detail"]
    s.db.execute("UPDATE receipts SET body=?", (canonical(record),))
    assert execute(s, query())["releases"][0]["replayed"]
    (s.root / key / pin / (record["digest"] + ".jsonl.gz")).write_bytes(b"bad")
    with pytest.raises(Hold):
        execute(s, query())


def test_partial_signed_and_tag(tmp_path):
    labels = [dict(key="team", value=x) for x in ("a", "b", "b")]
    s = collect(
        tmp_path,
        [
            source(Tags=labels),
            source(EffectiveCost=None, Tags=labels),
            source(EffectiveCost="NaN"),
            source(BillingCurrency="EUR", EffectiveCost="0"),
        ],
    )
    usd, eur = execute(s, query(measure="EffectiveCost"))["partitions"]
    assert (
        usd["missing"] == {"source_null": 1, "invalid": 1}
        and usd["coverage"] == "partial"
        and usd["sum"] == "7"
    )
    assert eur["sum"] == "0" and eur["coverage"] == "complete"
    assert (
        execute(s, query(tag=dict(namespace="", key="team", values=["a", "b"])))[
            "partitions"
        ][0]["sum"]
        == "20"
    )


def test_provider_semantics():
    usage = Charge(
        "coreweave", source(ConsumedQuantity="5", ConsumedUnit="GPU-Hours"), 1
    )
    assert usage.state("BilledCost") == "unsupported_by_provider"
    assert (
        Charge("oci", source(UsageQuantity="7", UsageUnit="Hours"), 1).values[
            "ConsumedQuantity"
        ]
        == 7
    )
    assert Charge(
        "gcp", source(x_Tags=[{"Key": "team", "Value": "abc", "x_Namespace": "one"}]), 1
    ).labels == [("one", "team", "abc")]
    assert (
        Charge(
            "databricks",
            source(BilledCost=0, ConsumedQuantity="2", ConsumedUnit="DBU"),
            1,
        ).state("BilledCost")
        == "unverified_rate"
    )
    assert (
        Charge("huawei", source(CommitmentDiscountID="example"), 1).values[
            "CommitmentDiscountId"
        ]
        == "example"
    )
    assert (
        Charge("atlas", source(InvoiceIssuer="issuer"), 1).values["InvoiceIssuerName"]
        == "issuer"
    )


def test_signed_invariants(tmp_path):
    for seed in range(8):
        rng = random.Random(seed)
        amounts = [rng.randint(-(10**10), 10**10) for _ in range(30)]
        rows = [
            source(
                BilledCost=str(Decimal(n).scaleb(-6)), x_ProductFamilyName=str(i % 3)
            )
            for i, n in enumerate(amounts)
        ]
        dest = tmp_path / str(seed)
        dest.mkdir()
        s = collect(dest, rows)
        result = execute(s, query(bucket=("day", "week", "month", "year")[seed % 4]))[
            "partitions"
        ][0]
        assert (
            Decimal(result["sum"])
            == sum(Decimal(g["sum"]) for g in result["groups"])
            == sum(Decimal(g["sum"]) for g in result["buckets"])
            == Decimal(sum(amounts)).scaleb(-6)
        )


def test_documented_example_values(tmp_path):
    from modules.focus_import.first_read import FirstRead

    row = source(
        BilledCost=0,
        EffectiveCost=0,
        ContractedCost="0.75",
        ContractedUnitPrice="0.000005",
        ConsumedQuantity=150000,
        ConsumedUnit="Requests",
        ChargeClass="Correction",
        PricingQuantity=150000,
        PricingUnit="Requests",
        RegionId="EEUR",
    )
    s = collect(tmp_path, [row])
    for key, amount in [
        ("BilledCost", "0"),
        ("ContractedCost", "0.75"),
        ("ConsumedQuantity", "150000"),
    ]:
        assert execute(s, query(measure=key))["partitions"][0]["sum"] == amount
    sample = source(
        ChargePeriodStart="2026-08-21T00:00:00-03:00",
        ChargePeriodEnd="2026-08-21T00:00:00-03:00",
        BillingCurrency="BRL",
        BillingAccountId="fixture",
        BilledCost="0.000068489346000",
        ConsumedQuantity="1.000000000000000",
        ConsumedUnit="InstanceSeconds",
    )
    worker = FirstRead(
        dict(
            provider="magalu",
            account="fixture",
            workspace="unit",
            start="2026-08-01T00:00:00Z",
            end="2026-09-01T00:00:00Z",
            approved=True,
        ),
        tmp_path,
        {"HB_FOCUS_WORKSPACE": "unit"},
    )
    with pytest.raises(Hold, match="period"):
        worker.validate_row(sample)
    assert Charge("magalu", sample, 1).values["BilledCost"] == Decimal(
        "0.000068489346000"
    )


def test_scoped_subaccount_and_unresolved_meter(tmp_path):
    payer = "demo-cloudflare-01"
    row = source(
        SubAccountId=payer,
        ResourceId=payer + "-resource",
        ConsumedQuantity="25",
        ConsumedUnit="Hours",
    )
    s = collect(tmp_path, [row, row])
    result = execute(s, query(groupBy=["SubAccountId"], limit=1))
    assert payer.encode() not in canonical(result)
    alias = result["details"][0]["fields"]["SubAccountId"]
    assert execute(s, query(filters={"SubAccountId": [payer]}))["matched"] == 0
    assert execute(s, query(filters={"SubAccountId": [alias]}))["matched"] == 2
    parts = execute(s, query(measure="ConsumedQuantity"))["partitions"]
    assert len(parts) == 2 and all(
        not part["additive"] and part["sum"] == "25" for part in parts
    )


@pytest.mark.parametrize("provider", ["magalu", "databricks"])
def test_receipt_bounds_and_native_timestamp(tmp_path, provider):
    from datetime import datetime, timezone
    from unittest.mock import patch
    from modules.focus_import.first_read import FirstRead

    s = Schedule(
        dict(
            demo=True,
            workspace="sample-workspace",
            primary="",
            data=str(tmp_path),
            catalog={provider: "daily"},
        )
    )
    cfg = s.profile(provider)
    row = source(BillingAccountId=cfg["account"])
    if provider == "magalu":
        row.update(
            BillingCurrency="BRL",
            ChargePeriodStart="2026-01-01T23:00:00-03:00",
            ChargePeriodEnd="2026-01-02T00:00:00-03:00",
        )
    else:
        row.update(
            ChargePeriodStart=datetime(2026, 1, 1, tzinfo=timezone.utc),
            ChargePeriodEnd=datetime(2026, 1, 2, tzinfo=timezone.utc),
        )
    w = FirstRead(cfg, tmp_path, {"HB_FOCUS_WORKSPACE": "sample-workspace"})
    with (
        patch.object(s, "worker", return_value=w),
        patch.object(w, "fetch", return_value=[row]),
    ):
        s.change(provider, "start", 0, s.view()["items"][0]["pin"])
        s.tick()
    receipt = s.costs()["entries"][0]
    bounds = {
        "basis": "receipt",
        "zone": "UTC",
        "from": cfg["start"],
        "until": cfg["end"],
    }
    q = query(
        connections=[provider],
        revision=receipt["revision"],
        window=cfg["start"],
        time=bounds,
    )
    assert execute(s, q)["partitions"][0]["sum"] == "10"
    assert execute(s, dict(q, time=dict(bounds, basis="charge_start")))[
        "matched"
    ] == int(provider != "magalu")
    with pytest.raises(Hold):
        execute(s, dict(q, time=dict(bounds, until="2026-01-03")))


def test_imported_basis_partitions():
    from decimal import Decimal
    from modules.focus_import.overview import imported_query

    rows = [
        (month, None, None, None, None, None,
         dict(provider=provider, currency=unit, effective_cost=Decimal(cost) if cost else None))
        for month, provider, unit, cost in [
            ("2025-12", "azure", "USD", "100000000000.000000000000000001"),
            ("2026-01", "azure", "USD", "-100000000000"),
            ("2026-01", "gcp", "USD", None),
            ("2026-01", "gcp", "EUR", "0"),
        ]
    ]
    result = imported_query(rows, "effective_cost")
    assert result["measure"] == "EffectiveCost" and result["matched"] == 4
    usd, eur = result["partitions"]
    assert usd["sum"] == "0.000000000000000001" and usd["known"] == 2
    assert usd["coverage"] == "partial" and usd["missing"] == {"missing": 1}
    assert usd["groups"][1]["sum"] is None and usd["groups"][1]["key"] == ("gcp",)
    assert usd["buckets"][1]["start"] == "2026-01"
    assert eur["unit"] == "EUR" and eur["sum"] == "0"
    assert imported_query([], "billed_cost")["partitions"] == []
