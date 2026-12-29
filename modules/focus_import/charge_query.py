from collections import Counter, defaultdict
from datetime import datetime, timedelta, timezone
from decimal import Decimal, localcontext

from .charge_model import (
    DIMENSIONS,
    MAPPING,
    MEASURES,
    PRICES,
    QUANTITY,
    TAG_KEYS,
    scalar,
    verified_charges,
)
from .first_read import Hold, canonical, decode, require, timestamp
from .schedule import digest
from .provider_period import month_label

EXTRA = {"Provider", "Connection", "BillingMonth"}
KEYS = DIMENSIONS | EXTRA
OPTIONS = {
    "view",
    "connections",
    "time",
    "measure",
    "filters",
    "groupBy",
    "bucket",
    "tag",
    "window",
    "revision",
    "limit",
    "snapshot",
}


def date(value):
    if len(value) == 10:
        return datetime.strptime(value, "%Y-%m-%d").replace(tzinfo=timezone.utc)
    return timestamp(value)


def validate(q):
    require(isinstance(q, dict) and q.keys() <= OPTIONS and q.get("view") == "supplier")
    accounts = q["connections"]
    require(
        isinstance(accounts, list)
        and 1 <= len(accounts) <= 64
        and all(scalar(v) for v in accounts)
        and len(set(accounts)) == len(accounts)
    )
    require(
        q["measure"] in MEASURES and q["bucket"] in ("day", "week", "month", "year")
    )
    t = q["time"]
    require(
        isinstance(t, dict)
        and set(t) == {"basis", "zone", "from", "until"}
        and (
            t["basis"] == "charge_start" or (t["basis"] == "receipt" and "window" in q)
        )
        and t["zone"] == "UTC"
    )
    start, end = date(t["from"]), date(t["until"])
    require(start < end <= start + timedelta(days=732))
    group = q["groupBy"]
    require(
        isinstance(group, list)
        and len(group) <= 5
        and len(set(group)) == len(group)
        and set(group) <= KEYS
    )
    filters = q.get("filters", {})
    require(isinstance(filters, dict) and filters.keys() <= KEYS)
    for key, items in filters.items():
        require(
            isinstance(items, list)
            and 1 <= len(items) <= 64
            and all(scalar(x) or (x == "" and key == "BillingMonth") for x in items)
        )
    if "tag" in q:
        tag = q["tag"]
        require(
            isinstance(tag, dict)
            and set(tag) == {"namespace", "key", "values"}
            and tag["key"] in TAG_KEYS
        )
        require(tag["namespace"] == "" or scalar(tag["namespace"]))
        require(
            isinstance(tag["values"], list)
            and 1 <= len(tag["values"]) <= 64
            and all(scalar(x) for x in tag["values"])
        )
    if "revision" in q or "window" in q:
        require(
            len(accounts) == 1
            and type(q["revision"]) is int
            and q["revision"] > 0
            and scalar(q["window"])
        )
    if "limit" in q:
        require(type(q["limit"]) is int and 0 <= q["limit"] <= 100)
    if "snapshot" in q:
        require(scalar(q["snapshot"]))
    return start, end


def releases(schedule, q, start, end):
    approved = {} if schedule.demo else schedule.approved()
    seen = set()
    ranges = {}
    chosen = []
    size = 0
    for key, pin, revision, body, raw in schedule.db.execute(
        "SELECT c.provider,c.pin,c.revision,c.body,r.body FROM cost_inputs c JOIN receipts r USING(provider,pin,revision) ORDER BY c.provider,c.start"
    ):
        if key not in q["connections"] or key not in schedule.keys:
            continue
        cfg = schedule.profile(key) if schedule.demo else approved.get(key)
        if (
            not cfg
            or digest(canonical(cfg)) != pin
            or schedule.get(key).get("pin") != pin
        ):
            continue
        r = decode(raw)
        if "window" in q and r["start"] != q["window"]:
            continue
        if "revision" in q:
            require(revision == q["revision"], "conflict")
        lo, hi = timestamp(r["start"]), timestamp(r["end"])
        provider = cfg["provider"]
        if q["time"]["basis"] == "receipt":
            require(lo == start and hi == end, "conflict")
        if provider == "magalu":
            hi += timedelta(hours=3)
        if lo >= end or hi <= start:
            continue
        owner = (provider, cfg["account"])
        require(owner not in ranges or ranges[owner] <= lo, "conflict")
        ranges[owner] = timestamp(r["end"])
        path = schedule.root / key / pin / (r["digest"] + ".jsonl.gz")
        require(
            not any(x.is_symlink() for x in (path, path.parent, path.parent.parent))
            and path.is_file()
            and r["projectionHash"] == digest(body),
            "conflict",
        )
        stat = path.stat()
        require(
            stat.st_size == r["archiveSize"] and stat.st_mtime_ns == r["modified"],
            "conflict",
        )
        size += r["bytes"]
        require(size <= 128 << 20 and len(chosen) < 512, "too_large")
        seen.add(key)
        chosen.append((key, pin, revision, r, path, cfg, body))
    require(seen == set(q["connections"]), "scope")
    return chosen


def vector(rows):
    return [
        [key, pin, rev, r["digest"], r["start"], r["end"]]
        for key, pin, rev, r, _, _, _ in rows
    ]


class Total:
    def __init__(self):
        self.amount = Decimal(0)
        self.missing = Counter()
        self.known = 0

    def add(self, line, basis):
        if basis in line.values:
            self.amount += line.values[basis]
            self.known += 1
        else:
            self.missing[line.state(basis)] += 1

    def result(self):
        return dict(
            sum=format(self.amount, "f") if self.known else None,
            known=self.known,
            missing=dict(self.missing),
            matched=self.known + sum(self.missing.values()),
            coverage="unavailable"
            if not self.known
            else "partial"
            if self.missing
            else "complete",
        )


def bucket(t, grain):
    if grain == "week":
        return (t.date() - timedelta(days=t.weekday())).isoformat()
    return t.date().isoformat()[: {"day": 10, "month": 7, "year": 4}[grain]]


def period(provider, row):
    if not row.get("BillingPeriodStart") or not row.get("BillingPeriodEnd"):
        return ""
    brazil = (
        provider == "magalu"
        and row.get("BillingCurrency") == "BRL"
        and all(
            str(row[k]).endswith("-03:00")
            for k in ("BillingPeriodStart", "BillingPeriodEnd")
        )
    )
    return month_label(
        provider,
        timestamp(row["BillingPeriodStart"]),
        timestamp(row["BillingPeriodEnd"]),
        brazil,
    )


def execute(schedule, q):
    try:
        start, end = validate(q)
    except (TypeError, KeyError, ValueError, OverflowError):
        raise Hold("invalid_query") from None
    rows = releases(schedule, q, start, end)
    pins = vector(rows)
    snapshot = digest(
        canonical(
            [
                schedule.root.name,
                MAPPING,
                pins,
                {k: v for k, v in q.items() if k != "snapshot"},
            ]
        )
    )
    require(q.get("snapshot", snapshot) == snapshot, "conflict")
    groups = defaultdict(Total)
    buckets = defaultdict(Total)
    totals = defaultdict(Total)
    subaccounts = {}
    prefix = "sub-" + digest(canonical([pins, q["time"]]))[:16] + "-"
    visible = KEYS | MEASURES.keys() | PRICES
    details = []
    basis = q["measure"]
    tag = q.get("tag")
    matched = 0
    with localcontext() as ctx:
        ctx.prec = 80
        for key, _, rev, r, path, cfg, body in rows:
            for charge, raw in verified_charges(path, r, cfg, body):
                if (
                    q["time"]["basis"] == "charge_start"
                    and not start <= charge.start < end
                ):
                    continue
                fields = charge.values | dict(
                    Provider=charge.provider,
                    Connection=key,
                    BillingMonth=period(charge.provider, raw),
                )
                if "SubAccountId" in fields:
                    child = (key, fields["SubAccountId"])
                    fields["SubAccountId"] = prefix + str(
                        subaccounts.setdefault(child, len(subaccounts) + 1)
                    )
                    require(len(subaccounts) <= 4096, "too_large")
                    charge.mapped["SubAccountId"] = "scope_alias"
                payer = cfg["account"]
                for dim in DIMENSIONS & fields.keys():
                    if (
                        dim != "SubAccountId"
                        and (dim.endswith("Id") or len(payer) >= 8)
                        and payer in fields[dim]
                    ):
                        fields[dim] = fields[dim].replace(payer, "••••")
                if any(
                    fields.get(k) not in values
                    for k, values in q.get("filters", {}).items()
                ):
                    continue
                if tag and not any(
                    payer not in ns
                    and payer not in v
                    and ns == tag["namespace"]
                    and k == tag["key"]
                    and v in tag["values"]
                    for ns, k, v in charge.labels or []
                ):
                    continue
                matched += 1
                unit = fields.get(MEASURES[basis])
                meter = None
                if basis in QUANTITY:
                    meter = (
                        charge.provider,
                        fields.get("ServiceName"),
                        fields.get("SkuId"),
                        fields.get("SkuMeter"),
                    )
                    if not any(meter[2:]) or not unit:
                        meter = (*meter, key, rev, charge.ordinal)
                kind = (
                    "estimate"
                    if charge.provider == "databricks" and basis not in QUANTITY
                    else "usage"
                    if basis in QUANTITY
                    else "supplier"
                )
                partition = (unit, kind, meter)
                group = tuple(fields.get(k) for k in q["groupBy"])
                for table, index in (
                    (totals, partition),
                    (groups, (partition, group)),
                    (buckets, (partition, bucket(charge.start, q["bucket"]))),
                ):
                    table[index].add(charge, basis)
                    require(len(table) <= 4096, "too_large")
                if len(details) < q.get("limit", 0):
                    details.append(
                        dict(
                            connection=key,
                            revision=rev,
                            ordinal=charge.ordinal,
                            fields={
                                k: str(v) for k, v in fields.items() if k in visible
                            },
                            mapped=charge.mapped,
                            states={
                                k: charge.state(k)
                                for k in DIMENSIONS
                                | MEASURES.keys()
                                | PRICES
                                | {"Tags"}
                                if k not in fields
                            },
                        )
                    )
        parts = {}
        for part, total in totals.items():
            unit, kind, meter = part
            parts[part] = dict(
                unit=unit,
                kind=kind,
                meter=meter,
                additive=meter is None or len(meter) == 4,
                groups=[],
                buckets=[],
                **total.result(),
            )
        for (part, key), total in groups.items():
            parts[part]["groups"].append(dict(key=key, **total.result()))
        for (part, key), total in buckets.items():
            parts[part]["buckets"].append(dict(start=key, **total.result()))
        for part in parts.values():
            part["buckets"].sort(key=lambda x: x["start"])
    require(vector(releases(schedule, q, start, end)) == pins, "conflict")
    out = dict(
        snapshot=snapshot,
        mapping=MAPPING,
        measure=basis,
        matched=matched,
        partitions=list(parts.values()),
        details=details,
        moreDetails=len(details) < matched,
        releases=[
            dict(
                connection=k,
                revision=v,
                start=r["start"],
                end=r["end"],
                replayed="detail" not in r,
            )
            for k, _, v, r, _, _, _ in rows
        ],
    )
    require(len(canonical(out)) <= 6 << 20, "too_large")
    return out
