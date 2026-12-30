from datetime import timedelta
from decimal import localcontext

from .query_totals import Total

from .charge_model import verified_charges
from .first_read import require, timestamp
from .schedule_sample import SAMPLE_MONTHS, sample_window


def allocation_input(path, receipt, config, body):
    provider = config["provider"]
    month = receipt["start"][:7]
    require(month in SAMPLE_MONTHS, "period")
    window = sample_window(config, SAMPLE_MONTHS.index(month))
    require(all(window[k] == receipt[k] for k in ("start", "end")), "period")
    days = (timestamp(window["end"]) - timestamp(window["start"])).days
    require(receipt["rows"] == 2 * days, "partial")
    billed = Total()
    counts = [0] * days
    usage = Total()
    fields = None
    common = None
    groups = {}
    with localcontext() as ctx:
        ctx.prec = 80
        for charge, row in verified_charges(path, receipt, config, body):
            start = charge.start
            day = (start - timestamp(window["start"])).days
            require(
                row["BillingAccountId"] == config["account"]
                and row["BillingPeriodStart"] == window["start"]
                and row["BillingPeriodEnd"] == window["end"]
                and 0 <= day < days
                and start
                < timestamp(row["ChargePeriodEnd"])
                <= start + timedelta(days=1)
                and timestamp(row["ChargePeriodEnd"]) <= timestamp(window["end"]),
                "scope",
            )
            counts[day] += 1
            if provider != "coreweave":
                require(
                    charge.values.get("BillingCurrency") == "USD"
                    and "BilledCost" in charge.values,
                    "scope",
                )
                billed.add(charge, "BilledCost")
            current = {
                k: charge.values.get(k, "")
                for k in ("ServiceName", "ServiceCategory", "SkuId", "ConsumedUnit")
            }
            require(not row.get("Tags") or charge.labels is not None, "scope")
            labels = {k: v for ns, k, v in charge.labels or [] if not ns}
            require(len(labels) == len(charge.labels or []), "scope")
            common = labels if common is None else {
                k: v for k, v in common.items() if labels.get(k) == v
            }
            key = (
                charge.values.get("SubAccountId", ""),
                charge.values.get("ResourceId", ""),
                tuple(sorted(labels.items())),
            )
            group = groups.setdefault(key, Total())
            require(charge.values.get("ConsumedQuantity", -1) >= 0, "partial")
            group.add(charge, "ConsumedQuantity")
            require(fields is None or current == fields, "scope")
            fields = current
            require("ConsumedQuantity" in charge.values, "partial")
            usage.add(charge, "ConsumedQuantity")
        units = usage.amount
        require(all(n == 2 for n in counts), "partial")
        require(
            units.is_finite() and 0 <= units <= 10**12 and units == int(units),
            "invalid_delivery",
        )
        cents = billed.amount * 100
        require(0 <= cents <= 10**12 and cents == int(cents), "invalid_delivery")
    dimensions = []
    for (sub, resource, tags), group in sorted(groups.items()):
        require(group.amount == int(group.amount), "invalid_delivery")
        dimensions.append(dict(
            SubAccount=sub, Resource=resource, Tags=dict(tags) or None,
            Quantity=int(group.amount), Rows=group.known,
        ))
    return dict(
        fields,
        Tags=common or None,
        Dimensions=dimensions,
        account=config["account"],
        provider=provider,
        month=month,
        digest=receipt["digest"],
        quantity=int(units),
        cents=int(cents),
    )
