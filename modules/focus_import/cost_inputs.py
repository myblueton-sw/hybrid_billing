from decimal import Decimal, localcontext

from .provider_period import month_label
from .first_read import require, timestamp


class CostInputs:
    def __init__(self, worker):
        self.worker = worker
        self.services = {}
        self.totals = {}

    def add(self, row):
        if self.worker.p == "coreweave":
            return
        amount = Decimal(str(row["BilledCost"]))
        require(
            amount.is_finite()
            and abs(amount.adjusted()) <= 36
            and len(amount.as_tuple().digits) <= 38
            and amount.as_tuple().exponent >= -30,
            "invalid_delivery",
        )
        currency = row["BillingCurrency"]
        service = row.get("ServiceName") or ""
        require(isinstance(service, str) and len(service) <= 512, "invalid_delivery")
        period = ""
        if row.get("BillingPeriodStart") and row.get("BillingPeriodEnd"):
            start = timestamp(row["BillingPeriodStart"])
            end = timestamp(row["BillingPeriodEnd"])
            require(start < end, "period")
            local_brazil = (
                self.worker.p == "magalu"
                and currency == "BRL"
                and all(
                    str(row[k]).endswith("-03:00")
                    for k in ("BillingPeriodStart", "BillingPeriodEnd")
                )
            )
            period = month_label(self.worker.p, start, end, local_brazil)
        kind = (
            "estimate"
            if self.worker.p == "databricks"
            else "input"
            if period
            else "unassigned"
        )
        group = (period, currency, kind)
        with localcontext() as ctx:
            ctx.prec = 80
            for table, key in (
                (self.totals, group),
                (self.services, group + (service,)),
            ):
                table[key] = table.get(key, Decimal(0)) + amount
        require(len(self.services) <= 4096, "too_large")

    def data(self):
        return {
            name: [[*key, format(value, "f")] for key, value in sorted(table.items())]
            for name, table in (("totals", self.totals), ("services", self.services))
        }
