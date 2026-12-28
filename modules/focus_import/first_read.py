import csv
import gzip
import hashlib
import io
import json
import os
import re
import tempfile
import time
from datetime import datetime, timezone
from decimal import Decimal
from pathlib import Path
from urllib.parse import urlsplit
from zipfile import ZipFile

import requests

from .first_read_sources import storage, query

LIMIT = 32 << 20
MAX_ROWS = 50000
UTC = timezone.utc


class Hold(Exception):
    pass


def require(test, reason="invalid_delivery"):
    if not test:
        raise Hold(reason)


def identifier(value):
    require(
        isinstance(value, str)
        and re.fullmatch(r"[A-Za-z0-9][A-Za-z0-9._-]{0,191}", value),
        "invalid_scope",
    )
    return value


def bounded(stream, limit=LIMIT, length=None):
    data = bytearray()
    while True:
        chunk = stream.read(min(65536, limit - len(data) + 1))
        if chunk == b"":
            break
        require(chunk and len(chunk) + len(data) <= limit, "too_large")
        data.extend(chunk)
    require(length is None or len(data) == int(length), "partial")
    return bytes(data)


def unpack(data, limit=LIMIT):
    require(len(data) <= limit, "too_large")
    if data.startswith(b"\x1f\x8b"):
        with gzip.GzipFile(fileobj=io.BytesIO(data)) as f:
            data = bounded(f, limit)
        require(not data.startswith(b"\x1f\x8b"), "nested_archive")
    return data


def materialize(items, limit=MAX_ROWS, budget=LIMIT):
    rows = []
    for row in items:
        require(len(rows) < limit, "too_large")
        budget -= len(canonical(row))
        require(budget >= 0, "too_large")
        rows.append(row)
    return rows


def unique(pairs):
    d = dict(pairs)
    require(len(d) == len(pairs))
    return d


def decode(data):
    return json.loads(data, parse_float=Decimal, object_pairs_hook=unique)


def records(data, limit=MAX_ROWS, budget=LIMIT):
    data = unpack(data, budget)
    if data.startswith(b"PAR1"):
        import pyarrow.parquet as pq

        f = pq.ParquetFile(io.BytesIO(data))
        require(
            f.metadata.num_rows <= limit
            and sum(
                f.metadata.row_group(i).total_byte_size for i in range(f.num_row_groups)
            )
            <= budget,
            "too_large",
        )
        return materialize(
            (
                row
                for batch in f.iter_batches(batch_size=128)
                for row in batch.to_pylist()
            ),
            limit,
            budget,
        )
    text = data.decode("utf-8-sig").strip()
    if not text:
        raise Hold("waiting")
    if text[0] == "[":
        from .delivery_stream import array_items

        return materialize(array_items(io.BytesIO(data)), limit, budget)
    if text[0] == "{":
        try:
            body = decode(text)
        except json.JSONDecodeError:
            return materialize(
                (decode(line) for line in io.StringIO(text) if line.strip()),
                limit,
                budget,
            )
        if isinstance(body, dict):
            if "BillingAccountId" in body:
                return [body]
            require(
                not any(
                    body.get(k)
                    for k in ("next", "next_page_token", "has_more", "errors")
                ),
                "partial",
            )
            body = body.get("data", body.get("result"))
        require(isinstance(body, list))
        return materialize(body, limit, budget)
    reader = csv.reader(io.StringIO(text), strict=True)
    keys = next(reader)
    require(all(keys) and len(set(keys)) == len(keys))
    return materialize(
        (dict(zip(keys, row, strict=True)) for row in reader if row), limit, budget
    )


def timestamp(value):
    t = datetime.fromisoformat(str(value).replace("Z", "+00:00"))
    require(t.tzinfo is not None, "timezone")
    return t.astimezone(UTC)


def canonical(value):
    return json.dumps(
        value, default=str, sort_keys=True, allow_nan=False, separators=(",", ":")
    ).encode()


def put_once(path, data):
    with tempfile.NamedTemporaryFile(dir=path.parent, delete=False) as out:
        tmp = Path(out.name)
        try:
            out.write(data)
            out.flush()
            os.fsync(out.fileno())
            out.close()
            try:
                os.link(tmp, path)
            except FileExistsError:
                require(path.read_bytes() == data, "changed_delivery")
        finally:
            tmp.unlink(missing_ok=True)


class FirstRead:
    def __init__(self, config, root, secret=os.environ):
        self.c = config
        self.secret = secret
        require(
            not set(config).difference(
                "provider account workspace start end approved inventory closedPrefix awsExport exportArn download_host org invoice team enterprise bucket region prefix tenant client storage profile principal project location view max_bytes user org_account role warehouse host".split()
            ),
            "configuration",
        )
        self.p, self.account, workspace = (
            identifier(config[k]) for k in ("provider", "account", "workspace")
        )
        self.start, self.end = (timestamp(config[k]) for k in ("start", "end"))
        require(
            self.start < self.end
            and (self.end - self.start).total_seconds() <= 31 * 86400,
            "date_range",
        )
        require(
            config["approved"] is True
            and config["workspace"] == secret.get("HB_FOCUS_WORKSPACE"),
            "approval",
        )
        self.root = (
            Path(root)
            / workspace
            / self.p
            / hashlib.sha256(canonical(config)).hexdigest()
        )
        for directory in (self.root.parent.parent, self.root.parent, self.root):
            require(not directory.is_symlink(), "storage")
            directory.mkdir(mode=0o700, exist_ok=True)
            require(
                directory.is_dir()
                and (os.name == "nt" or directory.stat().st_mode & 0o077 == 0),
                "storage",
            )
        self.budget = LIMIT
        self.http = requests.Session()
        self.http.trust_env = False

    def key(self, name="TOKEN"):
        key = self.secret.get("HB_FOCUS_" + name)
        require(key, "identity")
        return key

    def request(self, url, headers=None, **kwargs):
        method = "POST" if "json" in kwargs or "data" in kwargs else "GET"
        with self.http.request(
            method,
            url,
            headers=headers,
            timeout=(5, 30),
            stream=True,
            allow_redirects=False,
            **kwargs,
        ) as r:
            require(r.status_code != 401, "identity")
            require(r.status_code != 403, "permission")
            require(r.status_code not in (202, 204, 404, 429), "waiting")
            require(
                r.status_code in (200, 201)
                and "Content-Range" not in r.headers
                and "next" not in r.links,
                "partial",
            )
            raw = bounded(r.raw, self.budget, r.headers.get("Content-Length"))
            self.budget -= len(raw)
            data = unpack(raw)
            self.budget -= max(0, len(data) - len(raw))
            require(self.budget >= 0, "too_large")
            return data

    def download(self, url):
        u = urlsplit(url)
        require(
            u.scheme == "https"
            and u.netloc == self.c["download_host"]
            and re.fullmatch(r"[a-z0-9.-]+", u.netloc)
            and not u.fragment,
            "download_host",
        )
        self.http.cookies.clear()
        return self.request(url)

    def report(self, headers, start, end):
        from .file_lock import exclusive_lock

        if self.p == "atlas":
            url = (
                "https://cloud.mongodb.com/api/atlas/v2/orgs/"
                + self.account
                + "/invoices/"
                + identifier(self.c["invoice"])
                + "/reports"
            )
            headers["Accept"] = "application/vnd.atlas.2025-03-12+json"
            payload = dict(
                reportType="FOCUS", reportFormat="CSV", formatSpecVersion="1.3"
            )
            id_key = "reportId"
        elif self.p == "pinecone":
            url = "https://api.pinecone.io/admin/cost-usage-exports"
            headers["X-Pinecone-Api-Version"] = "2026-10"
            payload = dict(period_start=start, period_end=end)
            id_key = "id"
        else:
            url = "https://api.redislabs.com/v1/cost-report"
            payload = dict(startDate=start, endDate=end)
            id_key = "taskId"
        with exclusive_lock(self.root / "request.lock"):
            job = self.root / "report"
            if not job.exists():
                require(not (self.root / "submitted").exists(), "reconcile_submission")
                put_once(self.root / "submitted", b"pending")
                data = decode(self.request(url, headers, json=payload))
                put_once(job, identifier(data[id_key]).encode())
                raise Hold("report_pending")
            key = identifier(job.read_text())
            status = (
                "https://api.redislabs.com/v1/tasks/"
                if self.p == "redis"
                else url + "/"
            )
            entry = decode(self.request(status + key, headers))
            require(entry[id_key] == key)
            state = entry.get("state", entry.get("status"))
            require(
                state not in ("FAILED", "Failed", "processing-error"), "report_failed"
            )
            if self.p == "atlas":
                require(entry["invoiceId"] == self.c["invoice"])
                require(state == "SUCCEEDED", "report_pending")
                return records(self.download(entry["downloadUrl"]))
            if self.p == "redis":
                require(state == "processing-completed", "report_pending")
                report = identifier(entry["response"]["resource"]["costReportId"])
                return records(self.request(url + "/" + report, headers))
            require(state == "Completed", "report_pending")
            require(entry["period_start"] == start and entry["period_end"] == end)
            with ZipFile(io.BytesIO(self.download(entry["download_url"]))) as z:
                names = z.namelist()
                require(
                    len(names) <= 128
                    and len(set(names)) == len(names)
                    and sum(x.file_size for x in z.infolist()) <= LIMIT
                )
                with z.open("manifest.json") as member:
                    metadata = bounded(member)
                manifest = decode(metadata)
                left = LIMIT - len(metadata)
                require(0 < manifest["row_count"] <= MAX_ROWS, "too_large")
                files = sorted(k for k in names if k.endswith(".csv"))
                require(files and len(files) + 1 == len(names))
                rows = []
                for k in files:
                    with z.open(k) as member:
                        content = bounded(member, left, z.getinfo(k).file_size)
                    require(
                        not content.startswith(
                            (b"\x1f\x8b", b"PK", b"PAR1", b"{", b"[")
                        ),
                        "nested_archive",
                    )
                    part = records(content, MAX_ROWS - len(rows), left)
                    left -= max(len(content), sum(len(canonical(row)) for row in part))
                    require(left >= 0, "too_large")
                    rows.extend(part)
                require(len(rows) == manifest["row_count"] == entry["row_count"])
                return rows

    def bearer(self):
        if self.secret.get("HB_FOCUS_TOKEN"):
            return self.key()
        if self.p == "pinecone":
            raw = self.request(
                "https://login.pinecone.io/oauth/token",
                json=dict(
                    grant_type="client_credentials",
                    client_id=self.key("CLIENT_ID"),
                    client_secret=self.key("CLIENT_SECRET"),
                    audience="https://api.pinecone.io/",
                ),
            )
        elif self.p == "atlas":
            raw = self.request(
                "https://cloud.mongodb.com/api/oauth/token",
                auth=(self.key("CLIENT_ID"), self.key("CLIENT_SECRET")),
                data=dict(grant_type="client_credentials"),
            )
        elif self.p == "ibm":
            raw = self.request(
                "https://iam.cloud.ibm.com/identity/token",
                headers={"Accept": "application/json"},
                data=dict(
                    grant_type="urn:ibm:params:oauth:grant-type:apikey",
                    apikey=self.key("API_KEY"),
                ),
            )
        else:
            raise Hold("identity")
        token = decode(raw)["access_token"]
        require(isinstance(token, str) and token, "identity")
        return token

    def fetch(self):
        p, c = self.p, self.c
        start, end = [
            d.isoformat().replace("+00:00", "Z") for d in (self.start, self.end)
        ]
        if p in ("gcp", "snowflake", "databricks"):
            return sorted(
                query(self, require, identifier, MAX_ROWS, materialize), key=canonical
            )
        if p in (
            "aws",
            "azure",
            "oci",
            "huawei",
            "alibaba",
            "stackit",
            "ovh",
            "tencent",
            "nebius",
        ):
            return storage(
                self, require, identifier, records, bounded, unpack, canonical
            )
        if p in ("magalu", "redis", "ibm", "pinecone"):
            require(
                start.endswith("T00:00:00Z") and end.endswith("T00:00:00Z"),
                "date_range",
            )
        if p == "magalu":
            return records(
                self.request(
                    "https://api.magalu.cloud/consumption/usage",
                    {"x-api-key": self.key()},
                    params=dict(start_date=start[:10], end_date=end[:10]),
                )
            )
        if p == "redis":
            return self.report(
                {
                    "x-api-key": self.key("ACCOUNT_KEY"),
                    "x-api-secret-key": self.key("USER_KEY"),
                },
                start[:10],
                end[:10],
            )
        auth = {"Authorization": "Bearer " + self.bearer()}
        if p in ("atlas", "pinecone"):
            return self.report(auth, start[:10], end[:10])
        if p == "cloudflare":
            data = decode(
                self.request(
                    "https://api.cloudflare.com/client/v4/accounts/"
                    + self.account
                    + "/billable/usage",
                    auth,
                    json={"Metric": "cost", "TimePeriod": {"From": start, "To": end}},
                )
            )
            require(
                data["success"] is True
                and not data.get("errors")
                and not data.get("result_info", {}).get("cursor")
            )
            return data["result"]
        if p == "coreweave":
            rows, tokens = [], set()
            params = dict(start_time=start, end_time=end, format="json")
            for _ in range(100):
                page = decode(
                    self.request(
                        "https://api.coreweave.com/v1/billing/focus",
                        auth,
                        params=params,
                    )
                )
                require(page["schema"]["FocusVersion"] == "1.0")
                require(len(rows) + len(page["data"]) <= MAX_ROWS, "too_large")
                rows.extend(page["data"])
                token = page["next_page_token"]
                if not token:
                    return rows
                require(token not in tokens, "partial")
                tokens.add(token)
                params["page_token"] = token
            raise Hold("partial")
        if p == "ibm":
            require(
                self.start.day == 1
                and self.end.day == 1
                and self.start.month % 12 + 1 == self.end.month,
                "date_range",
            )
            return records(
                self.request(
                    "https://enterprise.cloud.ibm.com/v1/focus-reports",
                    auth,
                    params=dict(
                        enterprise_id=identifier(c["enterprise"]), month=start[:7]
                    ),
                )
            )
        if p == "grafana":
            require((self.end - self.start).total_seconds() <= 30 * 86400, "date_range")
            return records(
                self.request(
                    "https://grafana.com/api/orgs/" + identifier(c["org"]) + "/focus",
                    auth,
                    params=dict(
                        granularity="hourly", periodRangeStart=start, periodRangeEnd=end
                    ),
                )
            )
        if p == "vercel":
            return records(
                self.request(
                    "https://api.vercel.com/v1/billing/charges",
                    auth,
                    params={"teamId": identifier(c["team"]), "from": start, "to": end},
                )
            )
        raise Hold("provider")

    def first(self):
        for seconds in (0, 5, 10, 20, 40):
            if seconds:
                time.sleep(seconds)
            try:
                return self.collect()
            except Hold as exc:
                if str(exc) != "report_pending":
                    raise
        raise Hold("report_pending")

    def validate_row(self, r):
        require(
            all(re.fullmatch(r"[A-Za-z][A-Za-z0-9_]{0,127}", name) for name in r),
            "schema",
        )
        require(r["BillingAccountId"] == self.account, "scope")
        if self.p == "pinecone":
            require(r["x_OrganizationId"] == self.c["org"], "scope")
        require(
            self.start
            <= timestamp(r["ChargePeriodStart"])
            < timestamp(r["ChargePeriodEnd"])
            <= self.end,
            "period",
        )
        if self.p == "coreweave":
            amount = r["ConsumedQuantity"]
            require(r["ConsumedUnit"])
        else:
            amount = r["BilledCost"]
            require(re.fullmatch("[A-Z]{3}", r["BillingCurrency"]))
        require(
            not isinstance(amount, (float, bool)) and Decimal(str(amount)).is_finite()
        )

    def collect(self):
        rows = self.fetch()
        require(isinstance(rows, list) and rows, "waiting")
        require(len(rows) <= MAX_ROWS, "too_large")
        for r in rows:
            self.validate_row(r)
        body = canonical(
            {
                "workspace": self.c["workspace"],
                "provider": self.p,
                "start": self.c["start"],
                "end": self.c["end"],
                "basis": "estimate"
                if self.p == "databricks"
                else "usage"
                if self.p == "coreweave"
                else "source",
                "rows": rows,
            }
        )
        require(len(body) <= LIMIT, "too_large")
        put_once(self.root / "first.json", body)
        fields = set(rows[0])
        for row in rows:
            fields.intersection_update(row)
        return {"state": "first_read", "rows": len(rows), "fields": sorted(fields)}
