import csv
import gzip
import io
from datetime import datetime, timezone
from decimal import Decimal
from unittest.mock import Mock, patch

import pytest

from modules.focus_import.account_sources import window
from modules.focus_import.cost_inputs import CostInputs
from modules.focus_import.first_read import FirstRead, Hold, canonical
from modules.focus_import.provider_period import current_month, month_label
from tools.focus_approve import approve


def worker(root, p, month="2025-01", **cfg):
    config = window(
        dict(
            provider=p,
            workspace="unit",
            account="acct",
            approved=True,
            monthly=True,
            **cfg,
        ),
        month,
    )
    return FirstRead(
        config, root, {"HB_FOCUS_WORKSPACE": "unit", "HB_FOCUS_TOKEN": "fixture"}
    )


def csv_bytes(*rows):
    output = io.StringIO()
    w = csv.DictWriter(output, fieldnames=rows[0])
    w.writeheader()
    w.writerows(rows)
    return output.getvalue().encode()


def project(w, data):
    with patch.object(w, "request", side_effect=data) as mock:
        rows = w.fetch()
    projection = CostInputs(w)
    for row in rows:
        w.validate_row(row)
        projection.add(row)
    return rows, projection.data()["totals"], mock


def test_cloudflare_cost_envelope(tmp_path):
    w = worker(tmp_path, "cloudflare", "2025-05")
    row = dict(
        BillingAccountId="acct",
        BillingCurrency="USD",
        BilledCost=0,
        EffectiveCost=0,
        ChargeCategory="Usage",
        ChargeClass="Correction",
        ConsumedQuantity=150000,
        ConsumedUnit="Requests",
        ChargePeriodStart="2025-05-01T00:00:00Z",
        ChargePeriodEnd="2025-05-02T00:00:00Z",
        BillingPeriodStart=w.c["start"],
        BillingPeriodEnd=w.c["end"],
        x_ProductFamilyId="workers",
        x_ZoneName="example.invalid",
    )
    body = dict(success=True, errors=[], messages=[], result=[row])
    rows, totals, mock = project(w, [canonical(body)])
    assert rows == [row] and totals == [["2025-05", "USD", "input", "0"]]
    assert mock.call_args.args[0].endswith("/acct/billable/usage")
    assert mock.call_args.kwargs["json"] == dict(
        Metric="cost", TimePeriod=dict(From=w.c["start"], To=w.c["end"])
    )
    for extra in (
        dict(result_info=dict(total_pages=2)),
        dict(errors=[dict(code=1183)]),
    ):
        with pytest.raises(Hold):
            project(w, [canonical(body | extra)])


def test_coreweave_usage_and_cursor(tmp_path):
    w = worker(tmp_path, "coreweave", "2026-07")
    cols = dict(
        BillingAccountId="STRING",
        ChargePeriodStart="DATETIME",
        ChargePeriodEnd="DATETIME",
        ConsumedQuantity="DECIMAL",
        ConsumedUnit="STRING",
    )
    page = dict(
        schema=dict(
            FocusVersion="1.0",
            ColumnDefinition=[dict(ColumnName=k, DataType=v) for k, v in cols.items()],
        ),
        query=dict(start_time=w.c["start"], end_time=w.c["end"], group_by="location"),
        data_as_of="2026-08-25T15:00:00Z",
        data=[
            dict(
                BillingAccountId="acct",
                ChargePeriodStart=w.c["start"],
                ChargePeriodEnd="2026-07-01T01:00:00Z",
                ConsumedQuantity="8",
                ConsumedUnit="GPU Hours",
                x_ClusterId="cluster",
                x_ProductFamily="GPU Compute",
            )
        ],
    )
    first = canonical(dict(page, next_page_token="page2"))
    last = canonical(dict(page, next_page_token=""))
    rows, totals, mock = project(w, [first, last])
    assert len(rows) == 2 and not totals
    assert "page_token" not in mock.call_args_list[0].kwargs["params"]
    assert mock.call_args.kwargs["params"]["page_token"] == "page2"
    for bad in (
        first,
        canonical(dict(page, next_page_token="", data_as_of="2026-08-27T15:00:00Z")),
    ):
        with pytest.raises(Hold, match="partial"):
            project(w, [first, bad])


def test_grafana_inclusive_boundary(tmp_path):
    w = worker(tmp_path, "grafana", org="org")

    def charge(start, end):
        return dict(
            BillingAccountId="acct",
            ChargePeriodStart=start,
            ChargePeriodEnd=end,
            BilledCost="0.25",
            BillingCurrency="USD",
            BillingPeriodStart=w.c["start"],
            BillingPeriodEnd=w.c["end"],
        )

    a = charge("2024-12-31T23:01:00Z", "2025-01-01T00:02:04Z")
    b = charge("2025-01-30T23:02:04Z", "2025-01-31T00:01:46Z")
    c = charge("2025-01-31T23:02:04Z", "2025-02-01T00:01:46Z")
    rows, totals, mock = project(w, [csv_bytes(a, b, b), csv_bytes(b, b, c)])
    assert rows == [b, b, c] and totals == [["2025-01", "USD", "input", "0.75"]]
    assert (
        mock.call_args_list[0].kwargs["params"]["periodRangeEnd"]
        == mock.call_args.kwargs["params"]["periodRangeStart"]
        == "2025-01-31T00:00:00Z"
    )


def test_ibm_enterprise_account(tmp_path):
    w = worker(tmp_path, "ibm", "2024-06", enterprise="ent", ibmEndpoint="vpc")
    row = dict(
        BillingAccountId="acct",
        ChargePeriodStart=w.c["start"],
        ChargePeriodEnd=w.c["end"],
        BillingCurrency="EUR",
        BilledCost="-1.23000",
    )
    raw = gzip.compress(csv_bytes(row, dict(row, BillingAccountId="other")))
    rows, totals, mock = project(w, [raw])
    assert rows == [row] and totals[0][-1] == "-1.23000"
    assert (
        mock.call_args.args[0]
        == "https://private.enterprise.cloud.ibm.com/v1/focus-reports"
    )
    assert mock.call_args.kwargs["params"] == dict(month="2024-06", enterprise_id="ent")
    with pytest.raises(Hold, match="scope"):
        worker(tmp_path, "ibm", enterprise="ent", ibmEndpoint="private.example.invalid")


def test_magalu_d1_pagination(tmp_path):
    w = worker(tmp_path, "magalu")
    row = dict(
        SkuId="sku-1",
        ConsumedQuantity="1.000000000000000",
        ConsumedUnit="instances*seconds",
        BillingAccountId="acct",
        BillingCurrency="BRL",
        BilledCost="0.100000000000000",
        BillingPeriodStart="2025-01-01T00:00:00+00:00",
        BillingPeriodEnd="2025-02-01T00:00:00+00:00",
        ChargePeriodStart="2025-01-10T10:00:00+00:00",
        ChargePeriodEnd="2025-01-10T11:00:00+00:00",
        ProviderName="Magalu Cloud",
    )

    def page(offset, values):
        return canonical(
            dict(
                start_date="2025-01-01",
                end_date="2025-02-01",
                results=values,
                meta=dict(
                    page=dict(limit=1, offset=offset, count=len(values), total=2)
                ),
            )
        )

    first = page(0, [row])
    last = dict(
        row,
        BillingPeriodStart="2025-01-01T00:00:00-03:00",
        BillingPeriodEnd="2025-02-01T00:00:00-03:00",
        ChargePeriodStart="2025-01-31T00:00:00-03:00",
        ChargePeriodEnd="2025-02-01T00:00:00-03:00",
        BilledCost="0.000068489346000",
        Tags=None,
    )
    rows, totals, mock = project(w, [first, page(1, [last])])
    assert rows == [row, last] and Decimal(totals[0][-1]) == Decimal("0.100068489346")
    assert (
        mock.call_args.kwargs["params"]["offset"] == 1
        and "x-api-key" in mock.call_args.args[1]
    )
    for bad in (first, page(1, [])):
        with pytest.raises(Hold, match="partial"):
            project(w, [first, bad])
    with pytest.raises(Hold, match="period"):
        w.validate_row(dict(row, ChargePeriodEnd=row["ChargePeriodStart"]))


@pytest.mark.parametrize(
    ("month", "first", "last"),
    [("2025-01", "08", "08"), ("2025-03", "08", "07"), ("2025-11", "07", "08")],
)
def test_vercel_jsonl(tmp_path, month, first, last):
    w = worker(tmp_path, "vercel", month, team="app")
    assert w.c["start"][11:13] == first and w.c["end"][11:13] == last
    row = dict(
        BillingAccountId="acct",
        SubAccountId="app",
        SubAccountType="Team",
        BilledCost="2.5",
        BillingCurrency="USD",
        BillingPeriodStart=w.c["start"],
        BillingPeriodEnd=w.c["end"],
        ChargePeriodStart=w.c["start"],
        ChargePeriodEnd=month + "-02T" + first + ":00:00.000Z",
        ServiceName="Edge Requests",
        x_ServiceCategory="Vercel Delivery Network",
    )
    raw = gzip.compress(canonical(row) + b"\n" + canonical(row) + b"\n")
    rows, totals, mock = project(w, [raw])
    assert rows == [row, row] and totals == [[month, "USD", "input", "5.0"]]
    assert mock.call_args.kwargs["params"] == {
        "teamId": "app",
        "from": w.c["start"],
        "to": w.c["end"],
    }
    with pytest.raises(Hold, match="scope"):
        project(w, [canonical(dict(row, SubAccountId="other"))])
    org = worker(tmp_path, "vercel", month, org="acct")
    _, _, request = project(
        org,
        [
            canonical(
                dict(
                    row, SubAccountId=None, SubAccountName="Organization (unallocated)"
                )
            )
        ],
    )
    assert request.call_args.kwargs["params"]["orgId"] == "acct"
    with pytest.raises(Hold, match="waiting"):
        project(org, [b""])


def test_vercel_approval_and_retry(tmp_path):
    tmp_path.chmod(0o700)
    config = dict(account="acct", org="acct", monthly=True)
    approve(tmp_path, "vercel--org", config)
    with pytest.raises(Hold):
        approve(tmp_path, "vercel--both", dict(config, team="app"))
    with pytest.raises(Hold, match="duplicate"):
        approve(
            tmp_path, "vercel--team", dict(account="acct", team="app", monthly=True)
        )
    w = worker(tmp_path, "vercel", org="acct")
    response = Mock(status_code=503, headers={"Retry-After": "5400"})
    with patch.object(w.http, "request") as send:
        send.return_value.__enter__.return_value = response
        with pytest.raises(Hold, match="waiting") as exc:
            w.fetch()
    assert exc.value.retry_after == 5400


def test_provider_calendar():
    instant = datetime(2025, 1, 1, 0, 30, tzinfo=timezone.utc)
    assert current_month("vercel", instant) == "2024-12"
    assert current_month("pinecone", instant) == "2024-12"
    assert current_month("tencent", instant) == "2025-01"
    for name, template, expected in (
        ("huawei", "{yyyymm}", "202501"),
        ("oci", "{yyyy/mm}", "2025/01"),
        ("stackit", "{yyyymmdd-yyyymmdd}", "20250101-20250131"),
    ):
        assert (
            window(dict(provider=name, monthly=True, prefix=template + "/"), "2025-01")[
                "prefix"
            ]
            == expected + "/"
        )
    from modules.focus_import.first_read import timestamp

    start = timestamp("2024-12-31T16:00:00Z")
    end = timestamp("2025-01-31T15:59:59Z")
    assert month_label("huawei", start, end) == "2025-01"
    assert month_label("tencent", start, end) == ""


def test_brt_and_hourly_window_guards(tmp_path):
    w = worker(tmp_path, "magalu")
    row = dict(
        BillingAccountId="acct",
        BillingCurrency="BRL",
        BilledCost="1",
        ChargePeriodStart="2025-01-31T23:00:00-03:00",
        ChargePeriodEnd="2025-02-01T00:00:00-03:00",
    )
    w.validate_row(row)
    w.validate_row(
        dict(
            row,
            ChargePeriodStart="2025-01-31T22:00:00-03:00",
            ChargePeriodEnd="2025-01-31T23:00:00-03:00",
        )
    )
    for change in (
        dict(ChargePeriodStart="2025-01-31T23:00:00Z"),
        dict(ChargePeriodStart="2024-12-31T23:00:00-03:00"),
        dict(
            ChargePeriodStart="2025-01-31T21:00:00-03:00",
            ChargePeriodEnd="2025-02-01T00:01:00-03:00",
        ),
        dict(BillingCurrency="USD"),
    ):
        with pytest.raises(Hold, match="period"):
            w.validate_row(row | change)
    grafana = worker(tmp_path, "grafana", org="org")
    with pytest.raises(Hold, match="period"):
        grafana.validate_row(
            dict(
                row,
                ChargePeriodStart="2025-01-31T23:00:00Z",
                ChargePeriodEnd="2026-01-01T00:00:00Z",
            )
        )


@pytest.mark.parametrize("provider", ["vercel", "redis"])
def test_existing_demo_identity(tmp_path, provider):
    from modules.focus_import.schedule import Schedule

    account = "demo-" + provider + "-01"
    cfg = dict(
        provider=provider,
        account=account,
        approved=True,
        workspace="sample-workspace",
        start="2026-01-01T00:00:00Z",
        end="2026-01-02T00:00:00Z",
        prefix="day/",
        bucket="sample",
        exportArn="sample",
        team="sample",
        invoice="sample",
        org=account,
        enterprise="sample",
        download_host="reports.invalid",
    )
    row = dict(
        BillingAccountId=account,
        ChargePeriodStart=cfg["start"],
        ChargePeriodEnd=cfg["end"],
        BilledCost="1.20",
        BillingCurrency="USD",
    )
    service = Schedule(
        dict(
            demo=True,
            workspace=cfg["workspace"],
            primary="",
            data=str(tmp_path),
            catalog={provider: "daily"},
            rows={provider: [row]},
        )
    )
    try:
        assert service.profile(provider) == cfg
        info = service.view()["items"][0]
        service.change(provider, "start", 0, info["pin"])
        service.tick()
        if provider == "redis":
            assert service.get(provider)["status"] == "report_pending"
            service.put(provider, dict(service.get(provider), next=0))
            service.tick()
        assert service.costs()["entries"][0]["rows"] == 1
        assert service.profile(provider) == cfg
    finally:
        service.db.close()
