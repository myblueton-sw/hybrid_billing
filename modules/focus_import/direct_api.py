from datetime import timedelta
import io

from .first_read import (
    MAX_ROWS,
    Hold,
    decode,
    identifier,
    materialize,
    records,
    require,
    timestamp,
    unpack,
)
from .provider_period import utc_text


def magalu(worker, start, end):
    params = dict(
        start_date=start[:10], end_date=end[:10], limit=1000, offset=0, order="asc"
    )
    rows = []
    total = None
    for _ in range(100):
        page = decode(
            worker.request(
                "https://api.magalu.cloud/consumption/usage",
                {"x-api-key": worker.key()},
                params=dict(params),
            )
        )
        require(
            page["start_date"] == params["start_date"]
            and page["end_date"] == params["end_date"],
            "period",
        )
        meta = page["meta"]["page"]
        batch = page["results"]
        require(
            isinstance(batch, list)
            and all(
                type(meta[k]) is int for k in ("count", "total", "offset", "limit")
            ),
            "partial",
        )
        require(
            meta["offset"] == len(rows)
            and len(batch) == meta["count"]
            and len(batch) <= meta["limit"] <= params["limit"],
            "partial",
        )
        if total is None:
            total = meta["total"]
            require(0 <= total <= MAX_ROWS, "too_large")
        require(total == meta["total"] and len(rows) + len(batch) <= total, "partial")
        rows.extend(batch)
        if len(rows) == total:
            return rows
        require(batch, "partial")
        params["offset"] = len(rows)
    raise Hold("partial")


def cloudflare(worker, auth, start, end):
    data = decode(
        worker.request(
            "https://api.cloudflare.com/client/v4/accounts/"
            + worker.account
            + "/billable/usage",
            auth,
            json={"Metric": "cost", "TimePeriod": {"From": start, "To": end}},
        )
    )
    require(
        data["success"] is True
        and not data.get("errors")
        and isinstance(data.get("result"), list),
        "invalid_delivery",
    )
    info = data.get("result_info") or {}
    rows = data["result"]
    require(
        not info.get("cursor")
        and not info.get("cursors", {}).get("after")
        and info.get("total_pages", 1) <= 1
        and info.get("total_count", len(rows)) == len(rows),
        "partial",
    )
    return materialize(rows)


def coreweave(worker, auth, start, end):
    rows, tokens = [], set()
    params = dict(
        start_time=start,
        end_time=end,
        format="json",
        page_size=1000,
        group_by="location",
    )
    previous = None
    for _ in range(100):
        page = decode(
            worker.request(
                "https://api.coreweave.com/v1/billing/focus", auth, params=dict(params)
            )
        )
        schema = page["schema"]
        require(
            schema["FocusVersion"] == "1.0" and isinstance(page["data"], list), "schema"
        )
        if "ColumnDefinition" in schema:
            columns = {
                item["ColumnName"]: item["DataType"]
                for item in schema["ColumnDefinition"]
            }
            require(
                len(columns) == len(schema["ColumnDefinition"])
                and {
                    "BillingAccountId": "STRING",
                    "ConsumedQuantity": "DECIMAL",
                    "ConsumedUnit": "STRING",
                    "ChargePeriodStart": "DATETIME",
                    "ChargePeriodEnd": "DATETIME",
                }.items()
                <= columns.items(),
                "schema",
            )
        if "query" in page:
            query = page["query"]
            require(
                timestamp(query["start_time"]) == worker.start
                and timestamp(query["end_time"]) == worker.end
                and query["group_by"] == "location",
                "scope",
            )
        signature = (schema, page.get("data_as_of"), page.get("query"))
        require(previous is None or previous == signature, "partial")
        previous = signature
        require(len(rows) + len(page["data"]) <= MAX_ROWS, "too_large")
        rows.extend(page["data"])
        token = page["next_page_token"]
        require(isinstance(token, str), "partial")
        if not token:
            return rows
        require(token not in tokens and len(token) <= 8192 and page["data"], "partial")
        tokens.add(token)
        params["page_token"] = token
    raise Hold("partial")


def csv_rows(data):
    raw = unpack(data)
    require(
        not raw.startswith(b"PAR1")
        and (not raw.strip() or raw.decode("utf-8-sig").lstrip()[:1] not in ("[", "{")),
        "schema",
    )
    return records(raw)


def grafana(worker, auth):
    rows = []
    left = worker.start
    while left < worker.end:
        right = min(left + timedelta(days=30), worker.end)
        data = worker.request(
            "https://grafana.com/api/orgs/" + identifier(worker.c["org"]) + "/focus",
            auth,
            params=dict(
                granularity="hourly",
                periodRangeStart=utc_text(left),
                periodRangeEnd=utc_text(right),
            ),
        )
        batch = csv_rows(data)
        for row in batch:
            require(row["BillingAccountId"] == worker.account, "scope")
            a, b = (
                timestamp(row["ChargePeriodStart"]),
                timestamp(row["ChargePeriodEnd"]),
            )
            require(a < b and a <= right and b >= left, "period")
            if left <= a < right:
                require(len(rows) < MAX_ROWS, "too_large")
                rows.append(row)
        left = right
    return rows


def ibm(worker, auth, start):
    require(
        worker.start.day == 1
        and worker.end.day == 1
        and worker.start.month % 12 + 1 == worker.end.month,
        "date_range",
    )
    host = {
        "public": "enterprise.cloud.ibm.com",
        "vpc": "private.enterprise.cloud.ibm.com",
        "us-south": "private.us-south.enterprise.cloud.ibm.com",
        "us-east": "private.us-east.enterprise.cloud.ibm.com",
    }.get(worker.c.get("ibmEndpoint", "public"))
    require(host, "scope")
    data = worker.request(
        "https://" + host + "/v1/focus-reports",
        auth,
        params=dict(enterprise_id=identifier(worker.c["enterprise"]), month=start[:7]),
    )
    rows = csv_rows(data)
    require(all(r.get("BillingAccountId") for r in rows), "schema")
    selected = [r for r in rows if r["BillingAccountId"] == worker.account]
    require(not rows or selected, "scope")
    return selected


def vercel(worker, auth, start, end):
    c = worker.c
    require(bool(c.get("team")) != bool(c.get("org")), "scope")
    if c.get("team"):
        params = {"teamId": identifier(c["team"])}
    else:
        require(identifier(c["org"]) == worker.account, "scope")
        params = {"orgId": worker.account}
    raw = unpack(
        worker.request(
            "https://api.vercel.com/v1/billing/charges",
            {**auth, "Accept-Encoding": "gzip"},
            params=dict(params, **{"from": start, "to": end}),
        )
    )
    require(raw.strip(), "waiting")
    rows = materialize(decode(line) for line in io.BytesIO(raw) if line.strip())
    for row in rows:
        require(isinstance(row, dict) and "BillingAccountId" in row, "schema")
        if c.get("team"):
            require(row.get("SubAccountId") == c["team"], "scope")
    return rows
