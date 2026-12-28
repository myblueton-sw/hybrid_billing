import gzip
import hashlib
import json
from datetime import timedelta
from decimal import Decimal, localcontext
from types import SimpleNamespace

from .cost_inputs import CostInputs
from .first_read import canonical, require, timestamp
from .schedule_sample import SAMPLE_MONTHS, sample_window


def allocation_input(path, receipt, config, body):
    provider = config["provider"]
    month = receipt["start"][:7]
    require(month in SAMPLE_MONTHS, "period")
    window = sample_window(config, SAMPLE_MONTHS.index(month))
    require(all(window[k] == receipt[k] for k in ("start", "end")), "period")
    days = (timestamp(window["end"]) - timestamp(window["start"])).days
    require(receipt["rows"] == 2 * days, "partial")
    h = hashlib.sha256()
    inputs = CostInputs(SimpleNamespace(p=provider))
    counts = [0] * days
    units = Decimal(0)
    fields = None
    with gzip.open(path, "rb") as stream, localcontext() as ctx:
        ctx.prec = 80
        for _ in range(2 * days):
            line = stream.readline(65537)
            require(0 < len(line) <= 65536, "invalid_delivery")
            h.update(line)
            row = json.loads(line)
            start = timestamp(row["ChargePeriodStart"])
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
            inputs.add(row)
            if provider != "coreweave":
                require(row["BillingCurrency"] == "USD", "scope")
            current = {
                k: row.get(k) or ""
                for k in ("ServiceName", "ServiceCategory", "SkuId", "ConsumedUnit")
            }
            current["ConsumedUnit"] = (
                current["ConsumedUnit"] or row.get("UsageUnit") or ""
            )
            tags = row.get("Tags") or None
            if isinstance(tags, str):
                tags = json.loads(tags)
            if isinstance(tags, list):
                tags = {x["key"]: x["value"] for x in tags}
            current["Tags"] = tags
            require(fields is None or current == fields, "scope")
            fields = current
            units += Decimal(
                row.get("ConsumedQuantity") or row.get("UsageQuantity") or "0"
            )
        require(
            not stream.read(1) and h.hexdigest() == receipt["digest"],
            "invalid_delivery",
        )
        require(
            all(n == 2 for n in counts) and canonical(inputs.data()) == body, "partial"
        )
        require(
            units.is_finite() and 0 <= units <= 10**12 and units == int(units),
            "invalid_delivery",
        )
        cents = sum(inputs.totals.values()) * 100
        require(0 <= cents <= 10**12 and cents == int(cents), "invalid_delivery")
    return dict(
        fields,
        account=config["account"],
        provider=provider,
        month=month,
        digest=receipt["digest"],
        quantity=int(units),
        cents=int(cents),
    )
