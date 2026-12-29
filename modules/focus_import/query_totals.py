from collections import Counter
from decimal import Decimal


class Total:
    def __init__(self):
        self.amount = Decimal(0)
        self.missing = Counter()
        self.known = 0

    def add(self, line, basis):
        self.record(line.values.get(basis), None if basis in line.values else line.state(basis))

    def record(self, value, reason=None):
        if value is not None:
            self.amount += value
            self.known += 1
        else:
            self.missing[reason or "missing"] += 1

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


def partitions(totals, groups, buckets):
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
    return list(parts.values())
