import csv
import gzip
import hashlib
import io
from unittest.mock import patch
from zipfile import ZipFile

import pytest

from modules.focus_import.first_read import FirstRead, Hold, bounded, canonical, records

START = "2026-01-01T00:00:00Z"
END = "2026-01-02T00:00:00Z"
ROW = dict(
    BillingAccountId="sample",
    ChargePeriodStart=START,
    ChargePeriodEnd=END,
    BilledCost="-0.123400",
    BillingCurrency="USD",
    ConsumedQuantity="2.5",
    ConsumedUnit="Hours",
    x_OrganizationId="example",
)
OBJECTS = "aws azure oci ovh nebius tencent stackit alibaba huawei".split()
APIS = "cloudflare coreweave grafana vercel ibm magalu".split()


def as_csv():
    f = io.StringIO()
    w = csv.DictWriter(f, fieldnames=list(ROW))
    w.writeheader()
    w.writerow(ROW)
    return f.getvalue().encode()


def worker(root, p, **overrides):
    c = dict(
        provider=p,
        workspace="sandbox",
        account="sample",
        start=START,
        end=END if p != "ibm" else "2026-02-01T00:00:00Z",
        approved=True,
        team="team",
        org="example" if p != "vercel" else "",
        enterprise="enterprise",
        invoice="bill",
        download_host="reports.invalid",
    )
    c.update(overrides)
    env = {"HB_FOCUS_WORKSPACE": "sandbox"}
    for name in [
        "ACCOUNT_KEY",
        "USER_KEY",
        "API_KEY",
        "TOKEN",
        "CLIENT_ID",
        "CLIENT_SECRET",
    ]:
        env["HB_FOCUS_" + name] = "synthetic"
    return FirstRead(c, root, env)


@pytest.mark.parametrize("p", APIS)
def test_api(tmp_path, p):
    w = worker(tmp_path, p)
    raw = {
        "cloudflare": canonical(dict(success=True, result=[ROW])),
        "coreweave": canonical(
            dict(next_page_token="", schema=dict(FocusVersion="1.0"), data=[ROW])
        ),
        "grafana": as_csv(),
        "ibm": gzip.compress(as_csv()),
        "magalu": canonical(
            dict(
                start_date=START[:10],
                end_date=END[:10],
                results=[ROW],
                meta=dict(page=dict(limit=150, offset=0, count=1, total=1)),
            )
        ),
        "vercel": canonical(dict(ROW, SubAccountId="team")) + b"\n",
    }[p]
    with patch.object(w, "request", return_value=raw) as fetch:
        assert w.first()["rows"] == 1
        assert w.first()["rows"] == 1
        assert fetch.call_args.args[0].startswith("https://")
        if p == "magalu":
            assert "x-api-key" in fetch.call_args.args[1]
        else:
            assert "Authorization" in fetch.call_args.args[1]
        assert b"-0.123400" in (w.root / "first.json").read_bytes()


@pytest.mark.parametrize("p", OBJECTS)
def test_inventory(tmp_path, p):
    data = gzip.compress(as_csv())
    key = "day/a.csv.gz"
    w = worker(
        tmp_path, p, prefix="day/", inventory={key: hashlib.sha256(data).hexdigest()}
    )
    with patch("modules.focus_import.first_read_sources.bucket_reader") as bucket:
        for names, content, reason in [
            ([], data, "waiting"),
            ([key, key], data, "partial"),
            ([key], b"x", "changed_delivery"),
        ]:
            bucket.return_value = (names, lambda k, n: content)
            with pytest.raises(Hold, match=reason):
                w.first()
        bucket.return_value = ([key, "day/manifest.json"], lambda k, n: data)
        assert w.first()["rows"] == 1


@pytest.mark.parametrize("p", ["snowflake", "databricks", "gcp"])
def test_query_replay(tmp_path, p):
    w = worker(tmp_path, p)
    other = dict(ROW, BilledCost="0.002")
    with patch(
        "modules.focus_import.first_read.query",
        side_effect=[[ROW, other, ROW], [other, ROW, ROW], [other]],
    ):
        assert w.first()["rows"] == 3
        assert w.first()["rows"] == 3
        with pytest.raises(Hold, match="changed_delivery"):
            w.first()


@pytest.mark.parametrize("p", ["pinecone", "atlas", "redis"])
def test_reports(tmp_path, p):
    w = worker(tmp_path, p, end="2026-01-03T00:00:00Z" if p == "redis" else END)
    info = dict(id="job", reportId="job", taskId="job")
    url = "https://reports.invalid/file"
    report = as_csv()
    if p == "pinecone":
        from modules.focus_import.report_contracts import PINECONE_FIELDS

        text = io.StringIO()
        writer = csv.DictWriter(text, fieldnames=PINECONE_FIELDS)
        writer.writeheader()
        writer.writerow(ROW)
        data = io.BytesIO()
        with ZipFile(data, "w") as z:
            z.writestr("manifest.json", canonical(dict(row_count=1)))
            z.writestr("part-1-of-1.csv", text.getvalue().encode())
        report = data.getvalue()
        info.update(
            status="Completed",
            format="zip",
            size_bytes=len(report),
            file_expired=False,
            download_url_expires_at="2100-01-01T00:00:00Z",
            data_available_through=START[:10],
            period_start=START[:10],
            period_end=END[:10],
            row_count=1,
            download_url=url,
        )
    elif p == "atlas":
        info.update(
            invoiceId="bill",
            state="SUCCEEDED",
            downloadUrl=url,
            reportType="FOCUS",
            reportFormat="CSV",
            formatSpecVersion="1.3",
            expiresAt="2100-01-01T00:00:00Z",
        )
    else:
        info.update(
            status="processing-completed",
            commandType="costReportCreateRequest",
            response=dict(resource=dict(costReportId="doc.json")),
        )
        report = canonical([ROW])
    with (
        patch.object(
            w, "request", side_effect=[canonical(info), canonical(info), report]
        ) as call,
        patch("modules.focus_import.first_read.time.sleep"),
    ):
        assert w.first()["rows"] == 1
        if p != "redis":
            assert call.call_args.args == (url,)
    with pytest.raises(Hold, match="download_host"):
        w.download("https://other.invalid/file")


@pytest.mark.parametrize("p", ["pinecone", "atlas", "ibm"])
def test_exchange(tmp_path, p):
    w = worker(tmp_path, p)
    del w.secret["HB_FOCUS_TOKEN"]
    with patch.object(
        w, "request", return_value=canonical(dict(access_token="synthetic"))
    ):
        assert w.bearer() == "synthetic"


def test_reject(tmp_path):
    with pytest.raises(Hold, match="approval"):
        worker(tmp_path, "aws", workspace="another")
    with pytest.raises(Hold, match="approval"):
        worker(tmp_path, "aws", approved=False)
    w = worker(tmp_path, "vercel")
    for row, reason in [
        (dict(ROW, BillingAccountId="other"), "scope"),
        (dict(ROW, ChargePeriodEnd=START), "period"),
    ]:
        with (
            patch.object(
                w, "request", return_value=canonical(dict(row, SubAccountId="team"))
            ),
            pytest.raises(Hold, match=reason),
        ):
            w.first()
    assert not (w.root / "first.json").exists()

    class Short(io.BytesIO):
        def read(self, n):
            return super().read(min(n, 3))

    assert bounded(Short(b"test")) == b"test"
    with pytest.raises(Hold, match="partial"):
        bounded(Short(b"test"), length=8)
    with pytest.raises(Hold, match="too_large"):
        bounded(Short(b"test"), limit=3)
    with pytest.raises(Hold, match="too_large"):
        records(as_csv(), limit=0)
    with pytest.raises(Hold, match="nested_archive"):
        records(gzip.compress(gzip.compress(as_csv())))
