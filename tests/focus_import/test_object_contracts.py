import csv
import gzip
import hashlib
import io
from datetime import datetime
from decimal import Decimal
from types import SimpleNamespace
from unittest.mock import Mock, patch
from zipfile import ZIP_DEFLATED, ZipFile

import pytest

from modules.focus_import.delivery_stream import stream_objects
from modules.focus_import.first_read import FirstRead, Hold, canonical
from modules.focus_import.object_formats import csv_members


def worker(
    path,
    provider,
    prefix,
    start="2026-02-01T00:00:00Z",
    end="2026-03-01T00:00:00Z",
    **config,
):
    return FirstRead(
        dict(
            account="123456789012",
            workspace="sample",
            provider=provider,
            start=start,
            end=end,
            approved=True,
            closedPrefix=True,
            prefix=prefix,
            **config,
        ),
        path,
        {
            "HB_FOCUS_WORKSPACE": "sample",
            "HB_FOCUS_ACCESS_ID": "example",
            "HB_FOCUS_SECRET": "placeholder",
        },
    )


def values(w, **extra):
    return dict(
        {
            "BillingAccountId": w.account,
            "BillingCurrency": "USD",
            "BillingPeriodStart": w.c["start"],
            "BillingPeriodEnd": w.c["end"],
            "ChargePeriodStart": w.c["start"],
            "ChargePeriodEnd": w.c["end"],
            "ServiceName": "Storage",
            "BilledCost": "-0.010100",
        },
        **extra,
    )


def table(w, **overrides):
    data = io.StringIO()
    row = values(w, **overrides)
    out = csv.DictWriter(data, fieldnames=list(row))
    out.writeheader()
    out.writerow(row)
    return data.getvalue().encode("utf-8-sig")


def zipped(files):
    out = io.BytesIO()
    with ZipFile(out, "w", compression=ZIP_DEFLATED) as archive:
        for name, data in files.items():
            archive.writestr(name, data)
    return out.getvalue()


def collect(w, files):
    def read(key, limit):
        assert len(files[key]) <= limit
        return files[key]

    rows = list(stream_objects(w, lambda: (list(files), read)))
    for row in rows:
        w.validate_row(row)
    return rows


def test_aws_manifest_parquet_fields_and_numeric_types(tmp_path):
    pa = pytest.importorskip("pyarrow")
    pq = pytest.importorskip("pyarrow.parquet")
    prefix = "example-prefix/report/data/BILLING_PERIOD=2026-02/"
    w = worker(
        tmp_path,
        "aws",
        prefix,
        bucket="example",
        exportArn="arn:aws:bcm-data-exports:us-east-1:123456789012:export/report-123",
    )
    key = prefix + "report-00001.snappy.parquet"
    row = values(
        w,
        ChargePeriodStart=datetime(2026, 2, 1),
        ChargePeriodEnd=datetime(2026, 2, 2),
        BilledCost=-0.0101,
        EffectiveCost=0.007,
        x_Operation="ReadObject",
    )
    out = io.BytesIO()
    pq.write_table(
        pa.Table.from_pylist([row]), out, compression="snappy", coerce_timestamps="ms"
    )
    manifest = dict(
        executionId="run",
        exportArn=w.c["exportArn"],
        columns=[
            {
                "name": name,
                "type": "double"
                if isinstance(value, float)
                else "timestamp_milliseconds"
                if isinstance(value, datetime)
                else "string",
            }
            for name, value in row.items()
        ],
        dataFiles=["s3://example/" + key],
        additionalOutputFiles=[],
        additionalInfo={"rowCount": 1},
    )
    marker = prefix + "Manifest.json"
    result = collect(w, {marker: canonical(manifest), key: out.getvalue()})[0]
    assert result["BilledCost"] == Decimal("-0.0101")
    assert result["EffectiveCost"] == Decimal("0.007")
    assert result["ChargePeriodStart"] == w.start
    manifest["columns"].pop()
    with pytest.raises(Hold, match="schema"):
        collect(w, {marker: canonical(manifest), key: out.getvalue()})


def test_azure_manifest_run_counts(tmp_path):
    w = worker(tmp_path, "azure", "export/20260201-20260228/")
    files = {}
    for run, amount in [(1, "9.96"), (2, "4.81")]:
        folder = w.c["prefix"] + str(run) + "/"
        part = folder + "part0.csv"
        payload = table(w, BilledCost=amount, x_BillingProfileId="profile")
        marker = folder + "manifest.json"
        manifest = dict(
            manifestVersion="2024-04-01",
            exportConfig=dict(
                resourceId="/providers/Microsoft.CostManagement/exports/example",
                type="FocusCost",
                timeFrame="MonthToDate",
                dataVersion="1.2-preview",
            ),
            runInfo=dict(
                submittedTime=f"2026-03-0{run}T21:04:06.5234447Z",
                startDate=w.c["start"],
                endDate="2026-02-10T00:00:00Z" if run == 1 else w.c["end"],
            ),
            blobCount=1,
            byteCount=len(payload),
            dataRowCount=1,
            blobs=[dict(blobName=part, byteCount=len(payload), dataRowCount=1)],
        )
        files.update({marker: canonical(manifest), part: payload})
    assert [r["BilledCost"] for r in collect(w, files)] == ["4.81"]
    manifest["blobs"][0]["dataRowCount"] = 2
    manifest["dataRowCount"] = 2
    files[marker] = canonical(manifest)
    with pytest.raises(Hold, match="partial"):
        collect(w, files)
    manifest["exportConfig"]["type"] = "ReservationRecommendations"
    files[marker] = canonical(manifest)
    with pytest.raises(Hold):
        collect(w, files)


def test_oci_tenancy_bucket_and_subscription(tmp_path):
    tenancy = "ocid1.tenancy.oc1..example"
    w = worker(
        tmp_path,
        "oci",
        "FOCUS Reports/2026/02/",
        profile="reader",
        bucket=tenancy,
        region="eu-frankfurt-1",
    )
    key = w.c["prefix"] + "01/file-00001.csv.gz"
    sdk = Mock()
    sdk.config.from_file.return_value = dict(tenancy=tenancy, region=w.c["region"])
    client = sdk.object_storage.ObjectStorageClient.return_value
    client.list_objects.return_value.data = SimpleNamespace(
        objects=[SimpleNamespace(name=key)], next_start_with=None
    )

    def fetch(namespace, bucket, name):
        assert (namespace, bucket, name) == ("bling", tenancy, key)
        return SimpleNamespace(data=SimpleNamespace(raw=io.BytesIO(data)))

    client.get_object.side_effect = fetch
    with patch.dict("sys.modules", oci=sdk):
        data = gzip.compress(
            table(w, SubAccountId=tenancy, UsageQuantity="2", UsageUnit="Hours")
        )
        row = list(stream_objects(w))[0]
        w.validate_row(row)
        assert row["BillingAccountId"] != row["SubAccountId"]
        data = gzip.compress(table(w, SubAccountId="another"))
        with pytest.raises(Hold, match="scope"):
            list(stream_objects(w))
        sdk.config.from_file.return_value["tenancy"] = "another"
        with pytest.raises(Hold, match="scope"):
            list(stream_objects(w))


def test_alibaba_oss_zip_inventory_and_snapshot_isolation(tmp_path):
    w = worker(tmp_path, "alibaba", "bills/202602/")
    key = w.c["prefix"] + "20260203180000/123456789012_100_FOCUS_202602.zip"
    data = zipped(
        {"export.csv": table(w, X_InstanceID="example", X_CommodityCode="oss")}
    )
    assert collect(w, {key: data})[0]["X_InstanceID"] == "example"
    w.c["inventory"] = {key: hashlib.sha256(data).hexdigest()}
    with patch(
        "modules.focus_import.first_read_sources.bucket_reader",
        return_value=([key], lambda *_: data),
    ):
        assert w.first()["rows"] == 1
    del w.c["inventory"]
    with pytest.raises(Hold, match="partial"):
        collect(w, {key: data, key.replace("0318", "0418"): data})


def test_huawei_push_time_and_ordinal(tmp_path):
    w = worker(
        tmp_path,
        "huawei",
        "cost/test/202507/",
        "2025-06-30T16:00:00Z",
        "2025-07-31T16:00:00Z",
    )
    data = table(
        w,
        BillingPeriodEnd="2025-07-31T15:59:59Z",
        ChargePeriodEnd="2025-07-31T15:59:59Z",
        x_CostUnit="usage",
        CommitmentDiscountID="id",
    )
    key = w.c["prefix"] + "20250731T021846Z/FOCUS_COST_202507_000001.zip"
    files = {
        key: zipped({"cost.csv": data}),
        key.replace("31T", "30T"): zipped({"cost.csv": table(w)}),
    }
    rows = collect(w, files)
    assert len(rows) == 1 and rows[0]["CommitmentDiscountID"] == "id"
    files[key.replace("000001", "000003")] = files[key]
    with pytest.raises(Hold, match="partial"):
        collect(w, files)


@pytest.mark.parametrize(
    "provider,region,endpoint",
    [
        ("nebius", "eu-north1", "storage.eu-north1.nebius.cloud"),
        ("ovh", "sbg", "s3.sbg.io.cloud.ovh.net"),
        ("stackit", "eu01", "object.storage.eu01.onstackit.cloud"),
    ],
)
def test_s3_compatible_readers(tmp_path, provider, region, endpoint):
    boto3 = pytest.importorskip("boto3")
    prefix = {
        "nebius": "billing/export/",
        "ovh": "customer/2026/02/",
        "stackit": "reports/example/20260201-20260228/",
    }[provider]
    w = worker(tmp_path, provider, prefix, region=region, bucket="example")
    if provider == "nebius":
        files = {
            prefix + "hour.csv": table(
                w,
                x_ContainerId="container",
                x_ContractPriceId="price",
                x_UsageBasedDiscountIds='["example"]',
                EffectiveCost="0.001",
            )
        }
    elif provider == "ovh":
        files = {
            prefix + "15/13/focus.csv": table(w, BilledCost="5"),
            prefix + "15/14/focus.csv": table(w, BilledCost="8"),
        }
    else:
        files = {
            prefix + "202602280420/part_0001.csv.gz": gzip.compress(table(w)),
            prefix + "202603050420/part_0001.csv.gz": gzip.compress(
                table(
                    w,
                    InvoiceId="issued",
                    x_ProjectId="project",
                    x_CustomerAccountId="customer",
                )
            ),
        }
    with patch.object(boto3, "Session") as session:
        client = session.return_value.client.return_value
        client.list_objects_v2.return_value = dict(
            IsTruncated=False, Contents=[{"Key": k} for k in files]
        )
        client.get_object.side_effect = lambda Bucket, Key: dict(
            Body=io.BytesIO(files[Key])
        )
        rows = list(stream_objects(w))
        assert (
            session.return_value.client.call_args.kwargs["endpoint_url"]
            == "https://" + endpoint
        )
    assert len(rows) == 1
    w.validate_row(rows[0])
    if provider == "ovh":
        assert rows[0]["BilledCost"] == "8"
    if provider == "stackit":
        assert rows[0]["InvoiceId"] == "issued"
    if provider == "nebius":
        assert rows[0]["x_ContractPriceId"] == "price"


def test_stackit_example_preserves_both_periods(tmp_path):
    w = worker(
        tmp_path, "stackit", "run/", "2025-11-27T00:00:00Z", "2025-11-28T00:00:00Z"
    )
    data = table(
        w,
        BillingPeriodStart="2025-05-01T00:00:00Z",
        BillingPeriodEnd="2025-06-01T00:00:00Z",
        BilledCost="0.02178300000",
        BillingCurrency="EUR",
        x_CustomerAccountId="example",
        x_ProjectId="project",
    )
    row = collect(w, {"run/part_0001.csv.gz": gzip.compress(data)})[0]
    assert row["BillingPeriodStart"] != row["ChargePeriodStart"]
    assert Decimal(row["BilledCost"]) == Decimal("0.021783")


def test_tencent_prefers_final_month_over_daily(tmp_path):
    w = worker(
        tmp_path, "tencent", "focus/", "2024-11-30T16:00:00Z", "2024-12-31T16:00:00Z"
    )
    key = "focus/123456789012-202412-by_used_time-FOCUS-Bill Details.zip"
    data = zipped(
        {"monthly.csv": table(w, x_OwnerAccountID="owner", x_ComponentName="storage")}
    )
    daily = key.replace("202412-", "20241224-")
    rows = collect(w, {key: data, daily: zipped({"daily.csv": table(w)})})
    assert len(rows) == 1 and rows[0]["x_OwnerAccountID"] == "owner"
    with pytest.raises(Hold, match="scope"):
        collect(w, {key.replace(w.account, "another"): data})


@pytest.mark.parametrize(
    "files",
    [
        {"../outside.csv": b"x"},
        {"nested.zip": b"x"},
        {"a.csv": b"x", "A.csv": b"y"},
        {"test.csv": b"PK\x03\x04"},
    ],
)
def test_archives_reject_invalid_members(files):
    with pytest.raises(Hold, match="invalid_partition"):
        list(csv_members("alibaba", zipped(files), 1024))


def test_zip_budget():
    with pytest.raises(Hold, match="too_large"):
        list(csv_members("huawei", zipped({"large.csv": b"x" * 1025}), 1024))


def test_nebius_ambiguous_delivery(tmp_path):
    w = worker(tmp_path, "nebius", "hourly/")
    files = {"hourly/first.csv": table(w), "hourly/second.csv": table(w)}
    with pytest.raises(Hold, match="partial"):
        collect(w, files)


def test_authorized_members(tmp_path):
    from modules.focus_import.object_formats import source_row

    for p, child in [("aws", "123456789013"), ("oci", "ocid1.tenancy.oc1..child")]:
        w = worker(tmp_path, p, "export/", subAccounts=[child])
        row = values(w, SubAccountId=child)
        assert source_row(w, row) == row
        with pytest.raises(Hold, match="scope"):
            source_row(w, values(w, SubAccountId="foreign"))
        with pytest.raises(Hold, match="scope"):
            worker(tmp_path, p, "export/", subAccounts=[child, child])


def test_native_create_new_fallback(tmp_path):
    from botocore.exceptions import ClientError
    from modules.focus_import.first_read import require, bounded
    from modules.focus_import.first_read_sources import export_listing
    from modules.focus_import.object_formats import source_row

    prefix = "usage/data/BILLING_PERIOD=2026-02/"
    w = worker(
        tmp_path,
        "aws",
        prefix,
        bucket="example",
        awsExport="usage",
        exportArn="arn:aws:bcm-data-exports:us-east-1:123456789012:export/opaque-id",
    )
    client = Mock()
    marker = "usage/metadata/BILLING_PERIOD=2026-02/Manifest.json"
    part = prefix + "20260220T003000Z-run/usage-00001.csv.gz"

    def get(Bucket, Key):
        if Key == marker:
            doc = dict(
                exportArn=w.c["exportArn"],
                executionId="run",
                additionalInfo=dict(rowCount=1),
                dataFiles=["s3://example/" + part],
            )
            return {"Body": io.BytesIO(canonical(doc))}
        raise ClientError(dict(Error=dict(Code="NoSuchKey")), "GetObject")

    client.get_object.side_effect = get
    keys, _ = export_listing(w, client, require, bounded)
    assert part in keys and client.get_object.call_count == 2
    with pytest.raises(Hold, match="scope"):
        source_row(w, values(w, SubAccountId="123456789013"))
    w.c["account"] = "123456789013"
    with pytest.raises(Hold, match="scope"):
        export_listing(w, client, require, bounded)
