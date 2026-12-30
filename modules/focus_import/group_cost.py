import base64
import csv
import gzip
import io
import re
import zlib
from collections import defaultdict
from datetime import timedelta
from decimal import Decimal, localcontext

from .charge_model import Charge
from .commitment_scenario import Scenario, HOUR
from .cost_assistant import analyze
from .first_read import Hold, require, timestamp
from .provider_period import following, utc_text
from .schedule import digest

START = timestamp("2026-07-01T00:00:00Z")
END = timestamp("2026-10-01T00:00:00Z")
AFFILIATES = ("Electronics", "Semiconductor", "Mobility", "Finance", "Cloud")
MONTHS = ("2026-07", "2026-08", "2026-09")
SKU = "HANUL-M7I-4XL"
REGION = "ap-northeast-2"
FIELDS = "ProviderName BillingAccountId SubAccountId SubAccountName BillingCurrency BillingPeriodStart BillingPeriodEnd ChargePeriodStart ChargePeriodEnd RegionId ServiceCategory ServiceName SkuId ChargeCategory PricingCategory CommitmentDiscountId CommitmentDiscountStatus PricingUnit PricingQuantity x_BilledUnitPrice BilledCost".split()
LIMIT = 12 * 1024 * 1024
DAY = timedelta(days=1)


def structure():
    hour = START
    while hour < END:
        first = hour.replace(day=1, hour=0)
        period = [utc_text(first), utc_text(following(first))]
        for i, name in enumerate(AFFILIATES):
            prefix = [
                "AWS",
                "HANUL-GROUP",
                f"HN-{i + 1:02d}",
                name,
                "USD",
                *period,
                utc_text(hour),
            ]
            ec2 = prefix + [
                utc_text(hour + HOUR),
                REGION,
                "Compute",
                "Amazon EC2",
                SKU,
                "Usage",
            ]
            yield hour, i, "standard", ec2 + ["Standard", "", "", "Hours"]
            yield (
                hour,
                i,
                "covered",
                ec2 + ["Committed", "HANUL-EXISTING", "Used", "Hours"],
            )
            if hour.hour == 0:
                daily = prefix + [utc_text(hour + DAY), REGION]
                yield (
                    hour,
                    i,
                    "storage",
                    daily
                    + [
                        "Storage",
                        "Amazon S3",
                        "HANUL-S3",
                        "Usage",
                        "Standard",
                        "",
                        "",
                        "GB-Day",
                    ],
                )
                yield (
                    hour,
                    i,
                    "database",
                    daily
                    + [
                        "Databases",
                        "Amazon RDS",
                        "HANUL-RDS",
                        "Usage",
                        "Standard",
                        "",
                        "",
                        "Hours",
                    ],
                )
        hour += HOUR


def aggregate(raw, offer):
    require(raw.isascii() and b"\x00" not in raw)
    reader = csv.reader(io.StringIO(raw.decode("ascii"), newline=""), strict=True)
    require(next(reader, None) == FIELDS)
    require(
        isinstance(offer, dict)
        and offer.get("region") == REGION
        and offer.get("sku") == SKU
    )
    scenario = Scenario(offer, START, END, None, shared=True)
    by_day, services, totals = (defaultdict(Decimal) for _ in range(3))
    count = 0
    for hour, i, kind, expected in structure():
        row = next(reader, None)
        require(row is not None and len(row) == len(FIELDS) and row[:-3] == expected)
        require(
            all(re.fullmatch(r"[0-9]{1,12}(?:\.[0-9]{1,12})?", x) for x in row[-3:])
        )
        qty, price, cost = map(Decimal, row[-3:])
        require(qty > 0 and price > 0 and cost == qty * price)
        fields = dict(zip(FIELDS, row))
        count += 1
        if kind == "standard":
            scenario.observe(Charge("aws", fields, count), fields)
        totals[AFFILIATES[i], hour.month] += cost
        services[fields["ServiceName"]] += cost
        by_day[hour.date().isoformat()] += cost
    require(next(reader, None) is None)

    def item(amount, **keys):
        return dict(sum=format(amount, "f"), coverage="complete", **keys)

    part = item(
        sum(services.values()),
        unit="USD",
        kind="supplier",
        groups=[item(v, key=[k]) for k, v in services.items()],
        buckets=[item(v, start=k) for k, v in by_day.items()],
    )
    matrix = [
        dict(name=name, amounts=[format(totals[name, m], "f") for m in range(7, 10)])
        for name in AFFILIATES
    ]
    monthly = [
        format(sum(totals[name, m] for name in AFFILIATES), "f") for m in range(7, 10)
    ]
    return (
        part,
        scenario,
        dict(
            rows=count,
            months=MONTHS,
            affiliates=matrix,
            monthly=monthly,
            total=part["sum"],
        ),
    )


def uploaded(data):
    require(isinstance(data, dict))
    product = data.get("version") == "product-v1"
    require(set(data) == {"csv", "question", "version" if product else "scenario"})
    question = data["question"]
    require(
        isinstance(question, str)
        and 0 < len(question) <= 300
        and question.strip()
        and question.isprintable()
    )
    require(isinstance(data["csv"], str) and 0 < len(data["csv"]) <= 1000000)
    try:
        compressed = base64.b64decode(data["csv"], validate=True)
        with gzip.GzipFile(fileobj=io.BytesIO(compressed)) as stream:
            raw = stream.read(LIMIT + 1)
        require(0 < len(raw) <= LIMIT)
        if product:
            from .product_cost import products

            return products(raw, question)
        with localcontext() as ctx:
            ctx.prec = 100
            part, scenario, summary = aggregate(raw, data["scenario"])
    except (csv.Error, ValueError, EOFError, OSError, zlib.error):
        raise Hold("invalid_csv") from None
    return dict(
        snapshot=digest(raw),
        summary=summary,
        assistant=analyze(part, START, END, question, scenario),
    )
