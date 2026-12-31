import csv
import gzip
import io
from datetime import datetime, timedelta, timezone
from decimal import Decimal, localcontext
from zipfile import ZipFile

from .first_read import FirstRead, canonical, require, timestamp


WORKLOAD_UNITS = {
    "alibaba": (18, 7),
    "atlas": (6, 13),
    "aws": (1, 32),
    "azure": (24, 11),
    "cloudflare": (63, 21),
    "coreweave": (8, 16),
    "databricks": (25, 12),
    "gcp": (31, 17),
    "grafana": (14, 5),
    "huawei": (26, 9),
    "ibm": (10, 29),
    "magalu": (16, 37),
    "nebius": (15, 4),
    "oci": (28, 8),
    "ovh": (19, 34),
    "pinecone": (30, 42),
    "redis": (23, 3),
    "snowflake": (36, 20),
    "stackit": (39, 22),
    "tencent": (27, 41),
    "vercel": (52, 33),
}
VOLUME_FIELDS = {
    "ConsumedQuantity",
    "PricingQuantity",
    "UsageQuantity",
    "BilledCost",
    "ContractedCost",
    "EffectiveCost",
    "ListCost",
    "PricingCurrencyEffectiveCost",
    "PricingCurrencyListCost",
    "PricingCurrencyContractedCost",
}


def account_rows(config, rows):
    provider = config["provider"]
    original = "demo-" + provider + "-01"
    account = config["account"]
    units = WORKLOAD_UNITS[provider][int(account != original)]
    result = []
    with localcontext() as ctx:
        ctx.prec = 80
        for source in rows:
            row = dict(source)
            for k, value in source.items():
                if value and k in VOLUME_FIELDS:
                    row[k] = format(Decimal(value) * units, "f")
                elif value == original or (
                    k in ("SubAccountId", "ResourceId")
                    and isinstance(value, str)
                    and value.startswith(original + "-")
                ):
                    row[k] = account + value[len(original) :]
            result.append(row)
    return result


SAMPLE_MONTHS = ("2025-11", "2025-12", "2026-01", "2026-02")


def sample_window(config, index):
    month = datetime.strptime(SAMPLE_MONTHS[index], "%Y-%m").replace(
        tzinfo=timezone.utc
    )
    end = (month + timedelta(days=32)).replace(day=1)
    return dict(
        config,
        start=month.strftime("%Y-%m-%dT00:00:00Z"),
        end=end.strftime("%Y-%m-%dT00:00:00Z"),
    )


def month_rows(config, rows, index):
    month = timestamp(config["start"])
    days = (timestamp(config["end"]) - month).days
    result = []
    with localcontext() as context:
        context.prec = 80
        for day in range(days):
            date = month + timedelta(days=day)
            units = (
                2
                + index
                + (1 if date.weekday() < 5 else 0)
                + (1 if day % 7 == 0 else 0)
            )
            for source in rows:
                row = dict(source)
                for k, v in source.items():
                    if not v:
                        continue
                    if k == "BillingPeriodStart":
                        row[k] = config["start"]
                    elif k == "BillingPeriodEnd":
                        row[k] = config["end"]
                    elif k in VOLUME_FIELDS:
                        row[k] = format(Decimal(v) * units, "f")
                    elif isinstance(v, str) and v.startswith(
                        ("2026-01-01T", "2026-01-02T")
                    ):
                        delta = timestamp(v) - timestamp("2026-01-01T00:00:00Z")
                        row[k] = (date + delta).isoformat().replace("+00:00", "Z")
                result.append(row)
    return result


class SampleRead(FirstRead):
    def __init__(self, config, root, rows, scenario):
        super().__init__(config, root, {"HB_FOCUS_WORKSPACE": "sample-workspace"})
        self.rows = rows
        self.scenario = scenario

    def key(self, name="TOKEN"):
        return "sample"

    def bearer(self):
        return self.key()

    def csv(self):
        file = io.StringIO()
        writer = csv.DictWriter(file, fieldnames=list(self.rows[0]))
        writer.writeheader()
        writer.writerows(self.rows)
        return file.getvalue().encode()

    def request(self, url, headers=None, **kwargs):
        if self.p == "vercel":
            return b"".join(
                canonical(dict(row, SubAccountId=self.c["team"])) + b"\n"
                for row in self.rows
            )
        if self.p == "magalu":
            params = kwargs["params"]
            start = params["offset"]
            batch = self.rows[start : start + params["limit"]]
            return canonical(
                dict(
                    start_date=params["start_date"],
                    end_date=params["end_date"],
                    results=batch,
                    meta=dict(
                        page=dict(
                            limit=params["limit"],
                            offset=start,
                            count=len(batch),
                            total=len(self.rows),
                        )
                    ),
                )
            )
        if self.p == "cloudflare":
            return canonical(dict(success=True, result=self.rows))
        if self.p == "coreweave":
            return canonical(
                dict(
                    schema=dict(FocusVersion="1.0"), next_page_token="", data=self.rows
                )
            )
        if self.p in ("atlas", "redis", "pinecone"):
            from .report_contracts import PINECONE_FIELDS

            expiry = "2100-01-01T00:00:00Z"
            download = url.startswith("https://reports.invalid/") or url.endswith(
                "/cost-report/sample.json"
            )
            if self.p == "atlas":
                if download:
                    return self.csv()
                return canonical(
                    dict(
                        reportId="sample",
                        reportFormat="CSV",
                        reportType="FOCUS",
                        formatSpecVersion="1.3",
                        state="SUCCEEDED",
                        invoiceId=self.c["invoice"],
                        downloadUrl="https://reports.invalid/data",
                        expiresAt=expiry,
                    )
                )
            if self.p == "redis":
                if download:
                    return self.csv()
                return canonical(
                    dict(
                        taskId="sample",
                        commandType="costReportCreateRequest",
                        status="processing-completed",
                        response=dict(resource=dict(costReportId="sample.json")),
                    )
                )
            stream = io.StringIO()
            writer = csv.DictWriter(
                stream, fieldnames=PINECONE_FIELDS, extrasaction="ignore"
            )
            writer.writeheader()
            writer.writerows(self.rows)
            data = io.BytesIO()
            with ZipFile(data, "w") as z:
                z.writestr("manifest.json", canonical(dict(row_count=len(self.rows))))
                z.writestr("part-1-of-1.csv", stream.getvalue().encode())
            if download:
                return data.getvalue()
            return canonical(
                dict(
                    id="sample",
                    status="Completed",
                    format="zip",
                    file_expired=False,
                    period_start=self.c["start"][:10],
                    period_end=self.c["end"][:10],
                    data_available_through=(self.end - timedelta(days=1))
                    .date()
                    .isoformat(),
                    download_url="https://reports.invalid/data",
                    download_url_expires_at=expiry,
                    row_count=len(self.rows),
                    size_bytes=len(data.getvalue()),
                )
            )
        if self.p in ("grafana", "ibm"):
            return self.csv()
        return canonical(self.rows)

    def fetch(self):
        if self.p == "grafana" and (self.end - self.start).days > 30:
            cut = self.start + timedelta(days=30)
            result = []
            for start, end in [(self.start, cut), (cut, self.end)]:
                config = dict(self.c, start=start.isoformat(), end=end.isoformat())
                rows = [
                    r
                    for r in self.rows
                    if start <= timestamp(r["ChargePeriodStart"]) < end
                ]
                part = SampleRead(config, self.root, rows, self.scenario)
                batch = part.fetch()
                for row in batch:
                    part.validate_row(row)
                result.extend(batch)
            return result
        if self.p in ("gcp", "snowflake", "databricks"):
            return sorted(self.rows, key=canonical)
        return super().fetch()

    def sample_listing(self):
        from hashlib import sha256

        prefix = self.c["prefix"]
        keys = [prefix + str(i) + ".json.gz" for i in range(2)]
        scale = 25001 if self.scenario == "large" else 1
        blobs = {
            key: gzip.compress(
                b"["
                + b",".join(
                    [canonical(row) for row in self.rows[i::2]]
                    if scale == 1
                    else [canonical(self.rows[i])] * scale
                )
                + b"]",
                mtime=0,
            )
            for i, key in enumerate(keys)
        }
        if self.p == "aws":
            manifest = dict(
                executionId="sample",
                exportArn="sample",
                dataFiles=["s3://sample/" + k for k in keys],
            )
        elif self.p == "azure":
            manifest = dict(
                blobs=[dict(blobName=k, byteCount=len(v)) for k, v in blobs.items()]
            )
        else:
            manifest = dict(
                files=[
                    dict(key=k, sha256=sha256(v).hexdigest()) for k, v in blobs.items()
                ]
            )
        blobs[prefix + "manifest.json"] = canonical(manifest)
        if self.scenario == "partial":
            del blobs[keys[1]]

        def read(k, n):
            require(len(blobs[k]) <= n, "too_large")
            return blobs[k]

        return lambda: (list(blobs), read)
