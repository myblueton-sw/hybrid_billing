from decimal import Decimal, ROUND_HALF_EVEN, localcontext
from fractions import Fraction
from statistics import median

MICRO = Decimal("0.000001")
ZERO = Decimal(0)
TARGET = Decimal("0.80")
INVENTORY = ("Construction", "HN-5-0-0")
CATALOG = {
    ("AWS", "Amazon EC2"): ("AWS-0-01", "ap-northeast-2", (("EC2 RI", 32), ("Compute SP", 26))),
    ("AWS", "Amazon RDS"): ("AWS-1-01", "ap-northeast-2", (("RDS RI", 29),)),
    ("Azure", "Virtual Machines"): ("Azure-0-01", "koreacentral", (("Reserved VM", 33), ("Azure SP", 25))),
    ("Azure", "Azure SQL Database"): ("Azure-1-01", "koreacentral", (("SQL Reservation", 28),)),
    ("GCP", "Compute Engine"): ("GCP-0-01", "asia-northeast3", (("Resource CUD", 31), ("Flexible CUD", 24))),
    ("GCP", "Cloud SQL"): ("GCP-1-01", "asia-northeast3", (("Cloud SQL CUD", 23),)),
    ("OCI", "Compute"): ("OCI-0-01", "ap-seoul-1", (("Universal Credits", 18),)),
    ("OCI", "Autonomous Database"): ("OCI-1-01", "ap-seoul-1", (("Universal Credits", 16),)),
    ("Alibaba", "Elastic Compute Service"): ("Alibaba-0-01", "ap-northeast-2", (("ECS RI", 30), ("ECS SP", 24))),
    ("VMware", "vSphere Compute"): ("VMware-0-01", "seoul-dc1", (("VCF", 0),)),
}
SPEND = {"Compute SP", "Azure SP", "Flexible CUD", "Cloud SQL CUD", "ECS SP"}


def money(value):
    return format(value.quantize(MICRO, rounding=ROUND_HALF_EVEN), "f")


def project(history, length):
    result = [ZERO] * length
    for weekday in range(7):
        values = list(map(Fraction, history[weekday::7]))
        slope = median([(b - a) / (j - i) for i, a in enumerate(values)
                        for j, b in enumerate(values) if j > i])
        intercept = median([x - i * slope for i, x in enumerate(values)])
        for day in range((weekday - len(history)) % 7, length, 7):
            week = (len(history) + day) // 7
            result[day] = Decimal(round(max(0, intercept + week * slope) * 1000000)) * MICRO
    return result


def offer(name, discount, daily, price, service):
    total = sum(daily)
    factor = 1 - Decimal(discount) / 100
    hours = len(daily) * 24
    if name == "VCF":
        size = Decimal(8 * 2 * max(16, 12))
        unit = "cores"
        cost = Decimal(size * 420 * len(daily)) / 365
    elif name == "Universal Credits":
        size = Decimal(60000 if service == "Compute" else 24000)
        unit = "annual"
        cost = max(size * len(daily) / 365, total * factor)
    elif name in SPEND:
        size = Decimal(money(total * TARGET * factor / hours))
        unit = "budget"
        cost = size * hours + sum(max(ZERO, value - size * 24 / factor) for value in daily)
    else:
        size = total * TARGET // (hours * price)
        unit = "instances"
        cost = size * hours * price * factor + sum(max(ZERO, value - size * 24 * price) for value in daily)
    if not size:
        return None
    billed = money(cost)
    return dict(name=name, discount=discount, unit=unit, size=money(size),
                cost=billed, saving=money(total - Decimal(billed)))


def outlook(key, costs, covered, prices):
    provider, affiliate, resource, service, sku, region, unit = key
    with localcontext() as ctx:
        ctx.prec = 80
        daily = project(costs, 31)
        result = dict(month="2026-10", daily=list(map(money, daily)), total=money(sum(daily)),
                      validationMonth="2026-09", validation=money(sum(project(costs[:62], 30))),
                      offers=[], reason="scope")
        spec = CATALOG.get((provider, service))
        if not spec or spec[:2] != (sku, region) or unit != "Hours":
            return result
        if provider == "VMware" and (affiliate, resource) != INVENTORY:
            return dict(result, reason="inventory")
        if any(covered):
            return dict(result, reason="covered")
        if len(set(prices)) != 1 or prices[0] <= 0 or not sum(daily):
            return dict(result, reason="basis")
        choices = [offer(name, discount, daily, prices[0], service) for name, discount in spec[2]]
        valid = [choice for choice in choices if choice]
        return dict(result, offers=valid, reason=None if valid else "basis")
