import csv
import io
import sys
from contextlib import nullcontext
from datetime import datetime, timedelta, timezone
from decimal import Decimal
from types import SimpleNamespace
from unittest.mock import MagicMock, Mock, patch
from zipfile import ZipFile

import pytest

from modules.focus_import.cost_inputs import CostInputs
from modules.focus_import.first_read import FirstRead, Hold, canonical, timestamp

START = "2026-10-01T00:00:00Z"
END = "2026-11-01T00:00:00Z"
INVOICE = "1234567890abcdef00000000"
FUTURE = "2100-01-01T00:00:00Z"
URL = "https://downloads.invalid/export"
OWNER = "abcdefabcdefabcdef123456"
ORG = "-Organization"
COLUMNS = (
    "x_OrganizationId,SubAccountId,ResourceName,ResourceType,ChargePeriodStart,"
    "ChargePeriodEnd,BillingPeriodStart,BillingPeriodEnd,SkuId,ServiceName,"
    "PricingQuantity,PricingUnit,ConsumedQuantity,ConsumedUnit,ListUnitPrice,"
    "ListCost,ContractedUnitPrice,ContractedCost,EffectiveCost,BilledCost,"
    "BillingCurrency,PricingCategory,ChargeCategory,ChargeClass,ChargeFrequency,"
    "ServiceCategory,ServiceSubcategory,RegionId,RegionName,HostProviderName,"
    "ServiceProviderName,InvoiceIssuerName,InvoiceId,BillingAccountId,"
    "BillingAccountName,BillingAccountType,SubAccountName,SubAccountType,"
    "ResourceId,SkuPriceId,SkuMeter,ChargeDescription,x_CloudId,Tags,x_ProjectMetadata"
).split(",")


def worker(path, provider, **options):
    cfg = dict(
        workspace="sandbox",
        provider=provider,
        approved=True,
        account=OWNER,
        org=ORG,
        invoice=INVOICE,
        download_host="downloads.invalid",
        start=START,
        end=END,
    )
    secret = dict(
        HB_FOCUS_WORKSPACE="sandbox",
        HB_FOCUS_TOKEN="synthetic",
        HB_FOCUS_ACCOUNT_KEY="account",
        HB_FOCUS_USER_KEY="user",
    )
    return FirstRead(cfg | options, path, secret)


def row(**changes):
    return (
        dict(
            BillingAccountId=OWNER,
            BillingCurrency="USD",
            BillingPeriodStart=START,
            BillingPeriodEnd=END,
            ChargePeriodStart="2026-10-14T00:00:00Z",
            ChargePeriodEnd="2026-10-15T00:00:00Z",
            BilledCost="16.130",
            EffectiveCost="16.130",
            ServiceName="Support",
        )
        | changes
    )


def table(record, names=None):
    stream = io.StringIO()
    writer = csv.DictWriter(stream, fieldnames=names or record.keys())
    writer.writeheader()
    writer.writerow(record)
    return stream.getvalue().encode()


def response(code, obj):
    blob = obj if isinstance(obj, bytes) else canonical(obj)
    return nullcontext(
        SimpleNamespace(
            status_code=code,
            raw=io.BytesIO(blob),
            headers={"Content-Length": str(len(blob))},
            links={},
        )
    )


def submit(w, status, initial, done, data):
    w.http.request = Mock(
        side_effect=[
            response(status, initial),
            response(200, done),
            response(200, data),
        ]
    )
    with pytest.raises(Hold, match="report_pending"):
        w.fetch()
    assert (w.root / "report").exists()
    return w.http.request


def test_atlas_invoice(tmp_path):
    w = worker(tmp_path, "atlas")
    issued = dict(
        invoiceId=INVOICE,
        reportId="a" * 24,
        reportFormat="CSV",
        reportType="FOCUS",
        state="PENDING",
    )
    done = dict(
        issued,
        state="SUCCEEDED",
        formatSpecVersion="1.3",
        downloadUrl=URL,
        expiresAt=FUTURE,
    )
    calls = submit(
        w,
        201,
        issued,
        done,
        table(
            row(
                ServiceName="MongoDB Atlas",
                x_AtlasSku="sample",
                ContractApplied="Credit",
            )
        ),
    )
    assert w.collect()["rows"] == 1
    post, poll, download = calls.call_args_list
    assert post.args == (
        "POST",
        f"https://cloud.mongodb.com/api/atlas/v2/orgs/{OWNER}/invoices/{INVOICE}/reports",
    )
    assert post.kwargs["headers"] == {
        "Authorization": "Bearer synthetic",
        "Accept": "application/vnd.atlas.2025-03-12+json",
    }
    assert post.kwargs["json"] == dict(
        reportType="FOCUS", reportFormat="CSV", formatSpecVersion="1.3"
    )
    assert poll.args == ("GET", post.args[1] + "/" + "a" * 24)
    assert download.args == ("GET", URL) and download.kwargs["headers"] is None
    for changes in (
        dict(invoiceId="other"),
        dict(formatSpecVersion="1.2"),
        dict(reportFormat="JSON"),
        dict(expiresAt=START),
    ):
        w.http.request = Mock(return_value=response(200, done | changes))
        with pytest.raises(Hold):
            w.fetch()
        assert w.http.request.call_count == 1


def archive(owner=ORG, columns=COLUMNS, name="part-1-of-1.csv", manifest=None):
    stream = io.BytesIO()
    with ZipFile(stream, "w") as z:
        z.writestr("manifest.json", canonical(manifest or dict(row_count=1)))
        z.writestr(
            name,
            table(
                row(
                    x_OrganizationId=owner,
                    SkuId="support_pro",
                    PricingQuantity="1",
                    PricingUnit="Count",
                    ChargeCategory="Purchase",
                    ChargeFrequency="Recurring",
                    BillingAccountType="Organization",
                    ServiceProviderName="Pinecone",
                    InvoiceIssuerName="Pinecone",
                ),
                columns,
            ),
        )
    return stream.getvalue()


def pine(subdir, payload, **overrides):
    w = worker(subdir, "pinecone")
    initial = dict(
        id="example-export",
        format="zip",
        status="Pending",
        period_start=START,
        period_end=END,
    )
    done = dict(
        initial,
        status="Completed",
        row_count=1,
        size_bytes=len(payload),
        file_expired=False,
        period_start="2026-10-01",
        period_end="2026-11-01",
        data_available_through="2026-10-31",
        download_url=URL,
        download_url_expires_at=FUTURE,
    )
    calls = submit(w, 202, initial, done | overrides, payload)
    post = calls.call_args
    assert post.args == ("POST", "https://api.pinecone.io/admin/cost-usage-exports")
    assert post.kwargs["headers"]["X-Pinecone-Api-Version"] == "2026-10"
    assert post.kwargs["json"] == dict(
        period_start="2026-10-01", period_end="2026-11-01"
    )
    return w


def test_pinecone_export(tmp_path):
    w = pine(tmp_path, archive())
    assert w.collect()["fields"] == sorted(COLUMNS)
    assert w.http.request.call_args.kwargs["headers"] is None


@pytest.mark.parametrize(
    "file_options,detail",
    [
        ({"owner": "wrong"}, {}),
        ({"columns": COLUMNS[:-1]}, {}),
        ({"name": "part-2-of-2.csv"}, {}),
        ({"manifest": {"row_count": 2}}, {}),
        ({"manifest": {"row_count": 1, "parts": [{"row_count": 0}]}}, {}),
        ({}, {"file_expired": True}),
        ({}, {"size_bytes": 1}),
        ({}, {"row_count": 2}),
        ({}, {"data_available_through": "2026-10-30"}),
        ({}, {"period_end": "2026-11-02"}),
    ],
)
def test_pinecone_incomplete(tmp_path, file_options, detail):
    w = pine(tmp_path, archive(**file_options), **detail)
    with pytest.raises(Hold):
        w.collect()
    assert not (w.root / "first.json").exists()


def test_redis_calendar(tmp_path):
    w = worker(tmp_path, "redis")
    task = dict(
        taskId="task-example", commandType="costReportCreateRequest", status="received"
    )
    done = dict(
        task,
        status="processing-completed",
        response=dict(resource=dict(costReportId="report.csv")),
    )
    calls = submit(
        w, 202, task, done, table(row(ServiceName="Redis Cloud", BilledCost="-1.230"))
    )
    assert w.collect()["rows"] == 1
    post, poll, download = calls.call_args_list
    assert post.kwargs["json"] == dict(
        startDate="2026-10-01", endDate="2026-10-31", format="csv"
    )
    assert post.kwargs["headers"] == {
        "x-api-key": "account",
        "x-api-secret-key": "user",
    }
    assert poll.args == ("GET", "https://api.redislabs.com/v1/tasks/task-example")
    assert download.args == (
        "GET",
        "https://api.redislabs.com/v1/cost-report/report.csv",
    )
    w = worker(tmp_path, "redis", end="2026-10-02T00:00:00Z")
    with patch.object(w, "request") as network, pytest.raises(Hold, match="date_range"):
        w.fetch()
    network.assert_not_called()


def test_bigquery_preview_and_limit(tmp_path):
    w = worker(
        tmp_path,
        "gcp",
        project="jobs",
        location="US",
        view="approved.focus.export",
        max_bytes=1000,
    )
    sdk = MagicMock()
    client = sdk.Client.return_value
    sdk.QueryJobConfig = SimpleNamespace
    sdk.ScalarQueryParameter = lambda *args: args
    data = row(
        BilledCost=Decimal("-0.000000091"),
        ChargeCategory="Credit",
        Tags={"project": "a"},
    )
    result = MagicMock()
    result.schema = [SimpleNamespace(name=k) for k in data]
    result.__iter__.return_value = [data]
    job = Mock()
    job.result.return_value = result
    client.query.side_effect = [
        SimpleNamespace(total_bytes_processed=1000),
        job,
        SimpleNamespace(total_bytes_processed=1001),
    ]
    with patch.dict(sys.modules, {"google.cloud": SimpleNamespace(bigquery=sdk)}):
        assert w.collect()["rows"] == 1
        with pytest.raises(Hold, match="budget"):
            w.fetch()
    assert client.query.call_count == 3
    preview, actual, _ = client.query.call_args_list
    assert preview.kwargs["job_config"].dry_run and preview.args == actual.args
    assert actual.kwargs["job_config"].maximum_bytes_billed == 1000
    assert actual.kwargs["job_config"].query_parameters[-1] == (
        "account",
        "STRING",
        OWNER,
    )
    assert "BillingAccountId=@account" in actual.args[0]
    assert client.close.call_count == 2


@pytest.mark.parametrize("provider", ["snowflake", "databricks"])
def test_sql_costs(tmp_path, provider):
    w = worker(
        tmp_path,
        provider,
        org_account="org-test",
        role="reader",
        warehouse="compute",
        user="runner",
        view="catalog.finance.focus",
        host="demo.cloud.databricks.com",
    )
    sdk = MagicMock()
    conn = sdk.connect.return_value
    cursor = conn.cursor.return_value.__enter__.return_value
    record = row(
        BilledCost=Decimal("-0.10"),
        EffectiveCost=Decimal("-0.09"),
        ChargeClass="Correction",
        SubAccountId="unit",
    )
    modules = {"snowflake": SimpleNamespace(connector=sdk), "snowflake.connector": sdk}
    epoch = datetime(1970, 1, 1, tzinfo=timezone.utc)
    for field in (
        "BillingPeriodStart",
        "BillingPeriodEnd",
        "ChargePeriodStart",
        "ChargePeriodEnd",
    ):
        t = timestamp(record[field])
        record[field] = (
            t if provider == "snowflake" else (t - epoch) // timedelta(microseconds=1)
        )
    if provider == "databricks":
        modules = {"databricks": SimpleNamespace(sql=sdk)}
    else:
        record["ContractApplied"] = {"x_BalanceSource": "overage"}
    cursor.description = [(k,) for k in record]
    cursor.fetchmany.side_effect = [[tuple(record.values())], []]
    with patch.dict(sys.modules, modules):
        output = w.fetch()
    w.validate_row(output[0])
    costs = CostInputs(w)
    costs.add(output[0])
    assert costs.data()["totals"] == [
        ["2026-10", "USD", "estimate" if provider == "databricks" else "input", "-0.10"]
    ]
    sql, parameters = cursor.execute.call_args.args
    assert parameters[0] == OWNER and OWNER not in sql
    if provider == "snowflake":
        assert (
            'SNOWFLAKE.BILLING.FOCUS_COST_USAGE_V1_3 WHERE "BillingAccountId"=%s' in sql
        )
        assert sdk.connect.call_args.kwargs["authenticator"] == "oauth"
    else:
        assert "unix_micros(ChargePeriodStart)" in sql and "timestamp_micros(?)" in sql
        assert sdk.connect.call_args.kwargs["session_configuration"] == {
            "TIMEZONE": "UTC"
        }
    conn.close.assert_called_once()


@pytest.mark.parametrize("status", [409, 429, 503])
def test_pinecone_rejected_or_unknown(tmp_path, status):
    w = worker(tmp_path, "pinecone")
    with patch.object(w.http, "request", return_value=response(status, {})):
        with pytest.raises(Hold, match="waiting"):
            w.fetch()
    assert (w.root / "submitted").exists() == (status == 503)
    if status == 503:
        with pytest.raises(Hold, match="reconcile_submission"):
            w.fetch()


def test_token_version(tmp_path):
    w = worker(tmp_path, "pinecone")
    w.secret.pop("HB_FOCUS_TOKEN")
    w.secret.update(HB_FOCUS_CLIENT_ID="example", HB_FOCUS_CLIENT_SECRET="example")
    with patch.object(
        w.http, "request", return_value=response(200, dict(access_token="synthetic"))
    ) as request:
        assert w.bearer() == "synthetic"
        assert (
            request.call_args.kwargs["headers"]["X-Pinecone-Api-Version"] == "2026-04"
        )
