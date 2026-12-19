import csv
import gzip
import io
import json
import re
import sys
from collections import defaultdict
from concurrent.futures import ProcessPoolExecutor
from decimal import Decimal, localcontext
from pathlib import Path

from modules.focus_import.intake import MAX_BYTES, MAX_ROWS, sources
from modules.focus_import.model import coefficient, fixed, number

COSTS = ("BilledCost", "EffectiveCost")
COLUMNS = ("BillingCurrency", *COSTS)
MAPPING = {"columns": {k: k for k in COLUMNS}}


def totals():
    return defaultdict(lambda: [0, 0, 0, 0, 0])


def update(table, currency, values, parse):
    if not re.fullmatch("[A-Z]{3}", currency):
        currency = "QUARANTINED_NO_CURRENCY"
    row = table[currency]
    row[0] += 1
    for i, value in enumerate(values, 1):
        if value in ("", "NULL"):
            row[i + 2] += 1
        else:
            row[i] += parse(value)


def reference(table):
    return {key: [n, fixed(b), fixed(e), mb, me] for key, (n, b, e, mb, me) in table.items()}


def exact(text):
    return coefficient(number(text))


def verify_csv(path):
    expected, actual = totals(), totals()
    batches = 0
    with (gzip.open if path.suffix == ".gz" else open)(path, "rt", newline="", encoding="utf-8") as stream:
        data = csv.reader(stream, strict=True)
        names = next(data)
        indexes = [names.index(name) for name in COLUMNS]
        while True:
            with io.StringIO(newline="") as buf:
                writer = csv.writer(buf)
                writer.writerow(names)
                count = 0
                for row in data:
                    if len(row) != len(names):
                        raise ValueError("source width")
                    currency, billed, effective = (row[i] for i in indexes)
                    update(expected, currency, (billed, effective), Decimal)
                    writer.writerow(row)
                    count += 1
                    if count == MAX_ROWS or buf.tell() >= MAX_BYTES // 4:
                        break
                if not count:
                    break
                batch = buf.getvalue().encode("utf-8")
            batches += 1
            for item in sources(batch, MAPPING):
                update(actual, item["BillingCurrency"], (item[k] for k in COSTS), exact)
    result = reference(actual)
    if not batches or set(expected) != set(result):
        raise ValueError("empty sample or missing currency")
    for key, (n, b, e, mb, me) in result.items():
        if [n, Decimal(b), Decimal(e), mb, me] != expected[key]:
            raise ValueError("sample reconciliation failed")
    print(path.name, batches, json.dumps(result, sort_keys=True), flush=True)
    return result


def read_dump(path):
    table = totals()
    indexes = None
    with gzip.open(path, "rt", encoding="utf-8") as stream:
        for line in stream:
            if line.startswith("INSERT INTO "):
                fields = re.findall(r"`([^`]+)`", line)
                if fields[0] != "focus_data_table":
                    raise ValueError("unknown SQL table")
                names = fields[1:]
                indexes = [names.index(k) for k in COLUMNS]
            elif line.startswith("\t("):
                if not indexes or not line.rstrip().endswith(("),", ");")):
                    raise ValueError("SQL tuple format")
                row = next(csv.reader([line.strip()[1:-2]], quotechar="'", escapechar="\\", strict=True))
                if len(row) != len(names):
                    raise ValueError("SQL tuple width")
                currency, billed, effective = (row[i] for i in indexes)
                update(table, currency, (billed, effective), exact)
    if not table:
        raise ValueError("no SQL tuples")
    print(path.name, json.dumps(reference(table), sort_keys=True), flush=True)
    return reference(table)


if __name__ == "__main__":
    with localcontext() as ctx:
        ctx.prec = 64
        root = Path(sys.argv[1])
        for filename in sys.argv[2:] or ("focus_sample.csv", "focus_sample_10000.csv", "focus_sample_100000.csv.gz"):
            verify_csv(root / filename)
        with ProcessPoolExecutor(1) as pool:
            dump = pool.submit(read_dump, root / "focus_data_table.sql.gz")
            if verify_csv(root / "focus_data_table.csv.gz") != dump.result():
                raise ValueError("CSV and SQL totals differ")
