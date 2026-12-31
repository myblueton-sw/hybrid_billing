import csv
import io
import re
from datetime import date, datetime, timedelta, timezone
from zipfile import ZipFile

from .first_read import (
    LIMIT,
    MAX_ROWS,
    bounded,
    canonical,
    decode,
    records,
    require,
    timestamp,
)


PINECONE_FIELDS = (
    "x_OrganizationId SubAccountId ResourceName ResourceType ChargePeriodStart "
    "ChargePeriodEnd BillingPeriodStart BillingPeriodEnd SkuId ServiceName "
    "PricingQuantity PricingUnit ConsumedQuantity ConsumedUnit ListUnitPrice "
    "ListCost ContractedUnitPrice ContractedCost EffectiveCost BilledCost "
    "BillingCurrency PricingCategory ChargeCategory ChargeClass ChargeFrequency "
    "ServiceCategory ServiceSubcategory RegionId RegionName HostProviderName "
    "ServiceProviderName InvoiceIssuerName InvoiceId BillingAccountId "
    "BillingAccountName BillingAccountType SubAccountName SubAccountType "
    "ResourceId SkuPriceId SkuMeter ChargeDescription x_CloudId Tags x_ProjectMetadata"
).split()


def calendar_day(value):
    require(isinstance(value, str), "period")
    if re.fullmatch(r"\d{4}-\d{2}-\d{2}", value):
        return date.fromisoformat(value)
    instant = timestamp(value)
    require(instant.time() == datetime.min.time(), "period")
    return instant.date()


def redis_period(start, end):
    first = calendar_day(start)
    final = calendar_day(end) - timedelta(days=1)
    require(first < final < first + timedelta(days=40), "date_range")
    return dict(startDate=start, endDate=final.isoformat(), format="csv")


def check_envelope(worker, entry):
    if worker.p == "atlas":
        require(entry["invoiceId"] == worker.c["invoice"], "scope")
        require(entry["reportType"] == "FOCUS" and entry["reportFormat"] == "CSV")
        require(entry.get("formatSpecVersion", "1.3") == "1.3")
    elif worker.p == "pinecone":
        require(
            calendar_day(entry["period_start"]) == worker.start.date()
            and calendar_day(entry["period_end"]) == worker.end.date(),
            "period",
        )
        require(entry["format"] == "zip")
    else:
        require(entry["commandType"] == "costReportCreateRequest")


def atlas_rows(worker, entry):
    require(entry["state"] in ("PENDING", "RUNNING", "SUCCEEDED"))
    require(entry["state"] == "SUCCEEDED", "report_pending")
    require(entry["formatSpecVersion"] == "1.3")
    require(
        timestamp(entry["expiresAt"]) > datetime.now(timezone.utc), "report_pending"
    )
    data = worker.download(entry["downloadUrl"])
    require(not data.lstrip().startswith((b"{", b"[", b"PAR1", b"PK")))
    rows = records(data)
    require(
        all(row.get("InvoiceId") in (None, "", worker.c["invoice"]) for row in rows),
        "scope",
    )
    return rows


def pinecone_rows(worker, entry):
    require(entry["status"] in ("Completed", "Pending", "InProgress"))
    require(entry["status"] == "Completed", "report_pending")
    require(entry["file_expired"] is False, "report_failed")
    require(
        entry["data_available_through"] is not None
        and calendar_day(entry["data_available_through"])
        >= worker.end.date() - timedelta(days=1),
        "report_failed",
    )
    require(
        timestamp(entry["download_url_expires_at"]) > datetime.now(timezone.utc),
        "report_pending",
    )
    count = entry["row_count"]
    require(type(count) is int and count >= 0)
    require(count, "waiting")
    require(count <= MAX_ROWS, "too_large")
    size = entry["size_bytes"]
    require(type(size) is int and 0 < size <= LIMIT, "too_large")
    archive = worker.download(entry["download_url"])
    require(len(archive) == size, "partial")
    with ZipFile(io.BytesIO(archive)) as z:
        names = z.namelist()
        require(
            2 <= len(names) <= 128
            and len(set(names)) == len(names)
            and sum(x.file_size for x in z.infolist()) <= LIMIT
        )
        n = len(names) - 1
        files = [f"part-{i:0{len(str(n))}d}-of-{n}.csv" for i in range(1, n + 1)]
        require(sorted(names) == ["manifest.json", *files], "partial")
        with z.open("manifest.json") as member:
            metadata = bounded(member)
        manifest = decode(metadata)
        require(
            type(manifest["row_count"]) is int and count == manifest["row_count"],
            "partial",
        )
        for key in ("period_start", "period_end"):
            if key in manifest:
                require(
                    calendar_day(manifest[key]) == calendar_day(entry[key]), "period"
                )
        if "columns" in manifest:
            require(manifest["columns"] == PINECONE_FIELDS)
        left = LIMIT - len(metadata)
        rows = []
        for index, k in enumerate(files):
            with z.open(k) as member:
                content = bounded(member, left, z.getinfo(k).file_size)
            header = next(
                csv.reader(io.StringIO(content.decode("utf-8-sig")), strict=True), []
            )
            require(header == PINECONE_FIELDS, "schema")
            part = records(content, count - len(rows), left)
            require(part, "partial")
            if "parts" in manifest:
                parts = manifest["parts"]
                require(isinstance(parts, list) and len(parts) == n, "partial")
                expected = parts[index]
                require(
                    type(expected["row_count"]) is int
                    and expected["row_count"] == len(part),
                    "partial",
                )
                for key in ("name", "filename", "file_name"):
                    if key in expected:
                        require(expected[key] == k, "partial")
            left -= max(len(content), sum(len(canonical(row)) for row in part))
            require(left >= 0, "too_large")
            rows.extend(part)
        require(len(rows) == count, "partial")
        return rows
