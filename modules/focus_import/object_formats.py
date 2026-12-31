import io
import re
import stat
import struct
from datetime import datetime, timezone
from decimal import Decimal
from pathlib import PurePosixPath
from zipfile import ZIP_DEFLATED, ZIP_STORED, BadZipFile, ZipFile
from zlib import error as CompressionError


def source_row(worker, row, parquet=False):
    from .first_read import require

    if hasattr(worker, "children"):
        require(row.get("SubAccountId") in worker.children, "scope")
    elif worker.p == "aws" and worker.c.get("awsExport"):
        require(row.get("SubAccountId") in (None, "", worker.account), "scope")
    elif worker.p == "oci" and hasattr(worker, "report_tenancy"):
        require(row.get("SubAccountId") == worker.report_tenancy, "scope")
    if worker.p == "aws" and getattr(worker, "aws_fields", None):
        require(set(row) == worker.aws_fields, "schema")
    if parquet and worker.p == "aws":
        for key in (
            "ChargePeriodStart",
            "ChargePeriodEnd",
            "BillingPeriodStart",
            "BillingPeriodEnd",
        ):
            value = row.get(key)
            if isinstance(value, datetime) and value.tzinfo is None:
                row[key] = value.replace(tzinfo=timezone.utc)
        for key, value in row.items():
            if isinstance(value, float):
                converted = Decimal(str(value))
                require(converted.is_finite(), "invalid_delivery")
                row[key] = converted
    return row


def csv_members(provider, raw, budget):
    from .first_read import Hold, bounded, require

    require(provider in {"huawei", "alibaba", "tencent"}, "invalid_partition")
    require(raw.startswith(b"PK\x03\x04"), "invalid_partition")
    eocd = raw.rfind(b"PK\x05\x06", max(0, len(raw) - 65557))
    require(eocd >= 0 and len(raw) - eocd >= 22, "invalid_partition")
    count, size = struct.unpack_from("<HI", raw, eocd + 10)
    require(count <= 128 and size <= 1 << 20, "too_large")
    require(raw[max(0, eocd - 20) : eocd - 16] != b"PK\x06\x07", "invalid_partition")
    try:
        with ZipFile(io.BytesIO(raw)) as archive:
            entries = archive.infolist()
            require(0 < len(entries) == count, "too_large")
            seen = set()
            require(sum(e.file_size for e in entries) <= budget, "too_large")
            for entry in entries:
                name = entry.filename
                path = PurePosixPath(name)
                require(
                    name == entry.orig_filename
                    and str(path) == name
                    and not path.is_absolute()
                    and ".." not in path.parts
                    and "\\" not in name
                    and ":" not in name
                    and path.suffix.lower() == ".csv"
                    and name.casefold() not in seen
                    and not entry.flag_bits & 1
                    and stat.S_IFMT(entry.external_attr >> 16) in (0, stat.S_IFREG)
                    and entry.compress_type in (ZIP_STORED, ZIP_DEFLATED),
                    "invalid_partition",
                )
                seen.add(name.casefold())
            for entry in entries:
                with archive.open(entry) as stream:
                    data = bounded(stream, budget, entry.file_size)
                require(
                    data
                    and not data.startswith((b"PK", b"\x1f\x8b", b"PAR1", b"{", b"[")),
                    "invalid_partition",
                )
                budget -= len(data)
                yield data
    except (BadZipFile, EOFError, CompressionError, UnicodeDecodeError) as exc:
        raise Hold("invalid_partition") from exc


def instant(s, fmt):
    from .first_read import Hold, require

    try:
        value = datetime.strptime(s, fmt)
        require(value.strftime(fmt) == s, "period")
        return value
    except ValueError:
        raise Hold("period") from None


def selected_parts(worker, files):
    from .first_read import require

    p, prefix = worker.p, worker.c["prefix"]
    relative = [key[len(prefix) :] for key in files]
    if p == "alibaba":
        require(len({key.rpartition("/")[0] for key in relative}) == 1, "partial")
    if p == "ovh" and any(k.endswith("focus.csv") for k in relative):
        if relative == ["focus.csv"]:
            return files
        match = re.search(r"/?(\d{4})/(\d{2})/$", prefix)
        require(match, "scope")
        windows = {}
        for key in relative:
            part = re.fullmatch(r"(\d{2})(?:/(\d{2}))?/focus.csv", key)
            require(part, "partial")
            date = "".join(match.groups()) + part[1] + (part[2] or "00")
            t = instant(date, "%Y%m%d%H")
            require(t not in windows, "partial")
            windows[t] = key
        require(len({key.count("/") for key in relative}) == 1, "partial")
        return [prefix + windows[max(windows)]]
    if p == "tencent" and any(k.lower().endswith(".zip") for k in relative):
        windows = {}
        months = set()
        for key in relative:
            part = re.fullmatch(
                r"(\d+)-(\d{6})(\d{2})?-by_used_time-FOCUS-Bill Details\.zip", key
            )
            require(part and part[1] == worker.account, "scope")
            months.add(part[2])
            instant(part[2] + (part[3] or "01"), "%Y%m%d")
            windows[int(part[3] or "32")] = key
        require(len(months) == 1, "period")
        return [prefix + windows[max(windows)]]
    if p == "huawei" and any(key.lower().endswith(".zip") for key in relative):
        runs = {}
        months = set()
        for key in relative:
            part = re.fullmatch(
                r"(?:(\d{8}T\d{6}Z)/)?FOCUS_COST_(\d{6})_(\d{6})\.zip", key
            )
            require(part, "partial")
            months.add(part[2])
            t = instant(part[1], "%Y%m%dT%H%M%SZ") if part[1] else datetime.min
            runs.setdefault(t, {})[int(part[3])] = key
        require(
            len(months) == 1 and (len(runs) == 1 or datetime.min not in runs), "period"
        )
    elif p == "stackit" and any(
        k.endswith(".csv.gz") and "part_" in k for k in relative
    ):
        runs = {}
        for key in relative:
            part = re.fullmatch(r"(?:(\d{12})/)?part_(\d{4})\.csv\.gz", key)
            require(part, "partial")
            t = instant(part[1], "%Y%m%d%H%M") if part[1] else datetime.min
            runs.setdefault(t, {})[int(part[2])] = key
        require(
            len(runs) == 1
            or (datetime.min not in runs and re.search(r"\d{8}-\d{8}/$", prefix)),
            "scope",
        )
    else:
        return files
    latest = runs[max(runs)]
    require(sorted(latest) == list(range(1, len(latest) + 1)), "partial")
    return [prefix + latest[n] for n in sorted(latest)]


def azure_run(worker, keys, manifests, read, limit):
    from .first_read import decode, require, timestamp

    runs = {}
    sources = set()
    covered = set()
    ends = {}
    for manifest in manifests:
        directory = manifest.rsplit("/", 1)[0]
        info = decode(read(manifest, limit))
        config = info["exportConfig"]
        run = info["runInfo"]
        resource = config["resourceId"]
        require(resource and run["startDate"] and run["endDate"], "scope")

        def boundary(value):
            if re.fullmatch(r"[0-9]{4}-[0-9]{2}-[0-9]{2}T00:00:00(?:[.]0+)?", value):
                value += "Z"
            return timestamp(value)

        first = boundary(run["startDate"])
        end = boundary(run["endDate"])
        require(worker.start == first and first <= end <= worker.end, "scope")
        mtd = config.get("timeFrame") == "MonthToDate"
        sources.add(
            (
                directory.rsplit("/", 1)[0],
                resource,
                config["type"],
                config["dataVersion"],
                first,
                None if mtd else end,
            )
        )
        submitted = timestamp(run["submittedTime"])
        require(submitted not in runs, "partial")
        ends[submitted] = end
        parts = [b["blobName"] for b in info["blobs"]]
        require(all(k.rsplit("/", 1)[0] == directory for k in parts), "scope")
        runs[submitted] = [manifest, *parts]
        covered.update(runs[submitted])
    require(len(sources) == 1 and set(keys) == covered, "partial")
    require([ends[k] for k in sorted(ends)] == sorted(ends.values()), "partial")
    return runs[max(runs)]


def azure_counts(info):
    from .first_read import require

    blobs = info["blobs"]
    counts = {}
    sizes = {}
    if "exportConfig" in info:
        config = info["exportConfig"]
        require(
            config.get("type") == "FocusCost"
            and config.get("dataVersion")
            in ("1.0", "1.0r2", "1.0-preview(v1)", "1.2-preview"),
            "schema",
        )
    complete = "manifestVersion" in info or "exportConfig" in info
    for total, dest in (("byteCount", sizes), ("dataRowCount", counts)):
        if complete or total in info or any(total in b for b in blobs):
            for b in blobs:
                n = b.get(total)
                require(type(n) is int and n >= 0, "partial")
                dest[b["blobName"]] = n
            if complete or total in info:
                require(
                    type(info.get(total)) is int and sum(dest.values()) == info[total],
                    "partial",
                )
    if complete or "blobCount" in info:
        require(
            type(info.get("blobCount")) is int and info["blobCount"] == len(blobs),
            "partial",
        )
    return sizes, counts
