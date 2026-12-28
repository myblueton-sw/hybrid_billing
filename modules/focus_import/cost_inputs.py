from decimal import Decimal, localcontext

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
            if (
                start.day == 1
                and start == start.replace(hour=0, minute=0, second=0, microsecond=0)
                and end
                == start.replace(
                    month=start.month % 12 + 1, year=start.year + int(start.month == 12)
                )
            ):
                period = start.strftime("%Y-%m")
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
