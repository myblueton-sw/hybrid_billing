from datetime import timedelta
from decimal import Decimal, localcontext
from fractions import Fraction
import re

from .first_read import Hold, require, timestamp

HOUR = timedelta(hours=1)
EC2 = {
    "Amazon Elastic Compute Cloud",
    "Amazon Elastic Compute Cloud - Compute",
    "Amazon EC2",
    "EC2",
}


def exact(value):
    denominator = value.denominator
    for factor in (2, 5):
        while denominator % factor == 0:
            denominator //= factor
    if denominator != 1:
        raise ValueError()
    with localcontext() as ctx:
        ctx.prec = 180
        result = Decimal(value.numerator) / Decimal(value.denominator)
        if Fraction(result) != value:
            raise ValueError()
        return format(result, "f")


def validate_offer(offer):
    require(
        isinstance(offer, dict)
        and set(offer) == {"sku", "region", "years", "count", "ri", "sp", "confirmed"}
    )
    require(
        all(
            isinstance(offer[k], str)
            for k in ("sku", "region", "ri", "sp", "years", "count")
        )
    )
    require(offer["confirmed"] is True and offer["years"] in ("1", "3"))
    require(
        all(
            re.fullmatch(r"[a-zA-Z0-9][a-zA-Z0-9._-]{0,79}", offer[k])
            for k in ("region", "sku")
        )
    )
    require(
        re.fullmatch(r"[1-9][0-9]{0,4}", offer["count"])
        and int(offer["count"]) <= 10000
    )
    for key in ("ri", "sp"):
        require(
            re.fullmatch(r"[0-9]{1,12}(?:\.[0-9]{1,12})?", offer[key])
            and Decimal(offer[key]) > 0
        )


class Scenario:
    def __init__(self, offer, start, end, month, *, shared=False):
        validate_offer(offer)
        self.shared = shared
        self.scope = None
        self.offer = offer
        self.start, self.end = start, end
        self.hours = (end - start) // HOUR
        self.usage = {}
        self.rate = None
        self.service = None
        self.reason = None
        if (
            start.minute
            or start.second
            or start.microsecond
            or end - start != self.hours * HOUR
            or not 1 <= self.hours <= 24 * 92
            or (
                month is not None
                and (
                    start.strftime("%Y-%m") != month
                    or (end - HOUR).strftime("%Y-%m") != month
                )
            )
        ):
            self.reason = "window"

    def observe(self, charge, raw):
        f = charge.values
        if self.reason or charge.provider != "aws":
            return
        if f.get("SkuId") != self.offer["sku"]:
            return
        if not f.get("RegionId"):
            self.reason = "evidence"
            return
        if f["RegionId"] != self.offer["region"]:
            return
        if raw.get("ChargeClass") or f.get("ChargeCategory") != "Usage":
            self.reason = "evidence"
            return
        if any(
            raw.get(k)
            for k in (
                "CommitmentDiscountId",
                "CommitmentDiscountStatus",
                "CommitmentDiscountType",
                "CommitmentDiscountCategory",
            )
        ):
            return
        if f.get("PricingCategory") in ("Committed", "Dynamic", "Other"):
            return
        try:
            if not self.shared:
                scope = f.get("SubAccountId")
                require(scope and scope.strip() and self.scope in (None, scope))
                self.scope = scope
            lo = charge.start
            hi = timestamp(raw["ChargePeriodEnd"])
            if not (
                self.start <= lo < hi <= self.end
                and hi - lo == HOUR
                and (lo - self.start) % HOUR == timedelta(0)
            ):
                self.reason = "window"
                return
            require(
                f["ServiceName"] in EC2
                and f["ServiceCategory"] == "Compute"
                and f["PricingCategory"] == "Standard"
            )
            require(f["PricingUnit"].lower() in ("hour", "hours", "hrs", "hr", "h"))
            require(self.service in (None, f["ServiceName"]))
            quantity = Fraction(f["PricingQuantity"])
            amount = Fraction(f["BilledCost"])
            require(quantity > 0 and amount > 0)
            rate = amount / quantity
            require(self.rate in (None, rate))
        except (Hold, KeyError, ValueError, TypeError, OverflowError):
            self.reason = "evidence"
            return
        self.rate, self.service = rate, f["ServiceName"]
        self.usage[lo] = self.usage.get(lo, 0) + quantity

    def result(self):
        out = dict(offer=self.offer)
        if self.reason or not self.usage:
            return dict(out, reason=self.reason or "no_usage")
        count = int(self.offer["count"])
        covered = sum(min(x, count) for x in self.usage.values())
        baseline = sum(self.usage.values()) * self.rate
        avoided = covered * self.rate
        try:
            for key in ("ri", "sp"):
                hourly = Fraction(self.offer[key]) * count
                paid = hourly * self.hours
                out[key] = dict(
                    hourly=exact(hourly),
                    cost=exact(baseline - avoided + paid),
                    savings=exact(avoided - paid),
                )
            return dict(
                out,
                hours=self.hours,
                baseline=exact(baseline),
                avoided=exact(avoided),
                unused=exact(count * self.hours - covered),
            )
        except ValueError:
            return dict(offer=self.offer, reason="precision")
