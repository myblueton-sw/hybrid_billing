import csv
from decimal import Decimal
from pathlib import Path
import random
import sys

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))
from modules.focus_import.group_cost import FIELDS, structure


def generate(output):
    writer = csv.writer(output)
    writer.writerow(FIELDS)
    rng = random.Random(558)
    for hour, i, kind, fields in structure():
        local = (hour.hour + 9) % 24
        peak = 8 <= local < 19 and hour.weekday() < 5
        growth = hour.month - 7
        base = [550, 850, 360, 280, 600][i]
        if kind == "standard":
            quantity = (
                base
                + (base // 2 if peak else 0)
                + growth * (20 + i * 8)
                + rng.randint(-36, 36)
            )
            if i == 1 and hour.month == 9 and 10 <= hour.day <= 19:
                quantity += 620
            rate = "0.96"
        elif kind == "covered":
            quantity = base // 2
            rate = "0.62"
        elif kind == "storage":
            quantity = base * 1900 + growth * 12000 + hour.day * 1200
            rate = "0.0008"
        else:
            quantity = (base // 5 + growth * 4) * 24
            rate = "0.48"
        writer.writerow(
            fields + [quantity, rate, format(Decimal(rate) * quantity, "f")]
        )


if __name__ == "__main__":
    with Path(sys.argv[1]).open("x", encoding="ascii", newline="") as output:
        generate(output)
