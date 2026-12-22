import csv
import gzip
import hashlib
import json
import sys
from collections import defaultdict
from decimal import Decimal, localcontext
from pathlib import Path


def aggregate(path):
    digest = hashlib.sha256()
    with path.open("rb") as stream:
        for chunk in iter(lambda: stream.read(1048576), b""):
            digest.update(chunk)
    if digest.hexdigest() != "c198cda74cbde4b11b9be289815bda7e9ac62042f1d023ad9bc8fbf7bff1018c":
        raise ValueError("Expected the pinned FOCUS 1.0 sample CSV archive")
    groups = defaultdict(lambda: [0, Decimal(0), Decimal(0), set(), set(), 0])
    with gzip.open(path, "rt", encoding="utf-8", newline="") as stream:
        rows = csv.reader(stream, strict=True)
        columns = next(rows)
        indexes = [columns.index(name) for name in (
            "ProviderName", "BillingPeriodStart", "ServiceName", "ServiceCategory", "ChargeCategory",
            "BillingCurrency", "BilledCost", "EffectiveCost", "BillingAccountId", "PricingUnit")]
        for row in rows:
            if len(row) != len(columns):
                raise ValueError("Invalid column count")
            provider, start, service, category, charge, currency, billed, effective, account, unit = (row[i] for i in indexes)
            group = groups[provider, start[:7], service, category, charge.capitalize(), currency]
            group[0] += 1
            group[1] += Decimal(billed)
            group[2] += Decimal(effective)
            group[3].add(account)
            group[4].add(unit)
            group[5] += billed.startswith("-") and Decimal(billed) < 0
    if (sum(g[0] for g in groups.values()), sum(g[1] for g in groups.values()), sum(g[2] for g in groups.values())) != (
            5488359, Decimal("103121.71404690744"), Decimal("74923.43740661209")):
        raise ValueError("Source reconciliation failed")
    return [dict(provider=p, month=m, service=s, category=c, charge=k, currency=u, rows=n,
                 billed=format(b, "f"), effective=format(e, "f"), accounts=len(a), units=len(units), negatives=negatives)
            for (p, m, s, c, k, u), (n, b, e, a, units, negatives) in sorted(groups.items())]


if __name__ == "__main__":
    with localcontext() as context:
        context.prec = 64
        print(json.dumps(aggregate(Path(sys.argv[1])), separators=(",", ":")))
