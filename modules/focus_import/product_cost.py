import csv
import io
import re
from collections import defaultdict
from decimal import Decimal, localcontext

from .cost_assistant import analyze
from .first_read import require
from .group_cost import DAY, END, MONTHS, START
from .provider_period import utc_text
from .schedule import digest
from .product_diagnostics import diagnose, effects
from .product_outlook import outlook

FIELDS = "ProviderName SubAccountName ResourceId ServiceName SkuId RegionId PricingUnit BillingCurrency ChargePeriodStart ChargePeriodEnd PricingCategory PricingQuantity x_BilledUnitPrice BilledCost x_RedundantQuantity x_AlternativeUnitPrice".split()
PROVIDERS = ("AWS", "Azure", "GCP", "OCI", "Alibaba", "VMware")
DATES = tuple(START + DAY * i for i in range((END - START).days))
WINDOW = {(utc_text(d), utc_text(d + DAY)): i for i, d in enumerate(DATES)}


def number(value, cost=False):
    pattern = r"[0-9]{1,18}(?:\.[0-9]{1,6})?" if cost else r"[0-9]{1,9}(?:\.[0-9]{1,3})?"
    require(re.fullmatch(pattern, value))
    return Decimal(value)


def amount(value):
    return None if value is None else format(value, "f")


def line(row):
    category, quantity, rate, billed, removal, alternative = row
    qty, price, cost = number(quantity), number(rate), number(billed, True)
    require(qty > 0 and qty * price == cost)
    if category == "Committed":
        require(not removal and not alternative)
        return cost, Decimal(0), Decimal(0), True
    require(category == "Standard")
    alt = number(alternative) if alternative else None
    if not removal:
        return cost, None, None, False
    redundant = number(removal)
    require(redundant <= qty)
    rate_delta = None if alt is None else (qty - redundant) * (price - alt)
    return cost, redundant * price, rate_delta, False


def add(values):
    return None if None in values else sum(values, Decimal(0))


def stream(key, days):
    provider, affiliate, resource, service, sku, region, unit = key
    require(len(days) == len(DATES))
    costs, volumes, rates, covered, prices, quantities = zip(*(days[i] for i in range(len(DATES))))
    volume, rate = add(volumes), add(rates)
    return dict(
        provider=provider, affiliate=affiliate, resource=resource, service=service,
        sku=sku, region=region, unit=unit, daily=list(map(amount, costs)),
        monthly=[amount(sum(v for d, v in zip(DATES, costs) if d.month == m)) for m in (7, 8, 9)],
        total=amount(sum(costs)), forecast=amount(sum(costs[-7:])),
        volume=amount(volume), rate=amount(rate), savings=amount(add([volume, rate])),
        outlook=outlook(key, costs, covered, prices),
        quantityEffects=effects(costs, quantities),
        covered=sum(covered),
        coverageChange=any(a and not b for a, b in zip(covered, covered[1:])),
    )


def products(raw, question):
    require(raw.isascii() and b"\x00" not in raw)
    reader = csv.reader(io.StringIO(raw.decode("ascii"), newline=""), strict=True)
    require(next(reader, None) == FIELDS)
    series, ids, services = defaultdict(dict), {}, defaultdict(Decimal)
    daily = [Decimal(0)] * len(DATES)
    with localcontext() as ctx:
        ctx.prec = 100
        for row in reader:
            require(len(row) == len(FIELDS) and row[0] in PROVIDERS and row[7] == "USD")
            key = tuple(row[:7])
            require(all(re.fullmatch(r"[A-Za-z0-9][A-Za-z0-9 ._/-]{0,63}", v) and v == v.strip() for v in key))
            require(ids.setdefault((row[0], row[2]), key) == key)
            index = WINDOW.get(tuple(row[8:10]))
            require(index is not None and index not in series[key] and len(series) <= 240)
            values = line(row[10:])
            series[key][index] = (*values, Decimal(row[12]), Decimal(row[11]))
            daily[index] += values[0]
            services[row[0], row[3]] += values[0]
            require(len(services) <= 120)
        require(series)
        streams = [stream(k, series[k]) for k in sorted(series)]
        part = dict(
            sum=amount(sum(daily)),
            groups=[dict(key=[p + " · " + s], sum=amount(v), coverage="complete")
                    for (p, s), v in sorted(services.items())],
            buckets=[dict(start=d.date().isoformat(), sum=amount(v), coverage="complete")
                     for d, v in zip(DATES, daily)],
        )
        assistant = analyze(part, START, END, question, None)
        if assistant["focus"]:
            diagnose(streams, assistant["focus"])
        return dict(version="product-v1", snapshot=digest(raw), months=MONTHS,
                    currency="USD", streams=streams, total=part["sum"],
                    assistant=assistant)
