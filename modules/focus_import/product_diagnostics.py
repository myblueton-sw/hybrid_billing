from decimal import Decimal
from fractions import Fraction

from . import cost_assistant


def effects(costs, quantities):
    bounds = (0, 31, 62, 92)
    result = []
    for a, b, c in zip(bounds, bounds[1:], bounds[2:]):
        before = sum(quantities[a:b])
        change = sum(quantities[b:c]) - before
        effect = Fraction(change) * Fraction(sum(costs[a:b])) / Fraction(before)
        result.append(format(Decimal(round(effect * 1000000)).scaleb(-6), "f"))
    return result


def profile(row):
    actual = Decimal(row["monthly"][2])
    change = actual - Decimal(row["monthly"][1])
    quantity = Decimal(row["quantityEffects"][1])
    error = abs(Decimal(row["outlook"]["validation"]) - actual)
    tests = []
    if quantity:
        tests.append("usage")
    if change != quantity:
        tests.append("rate")
    if abs(change - quantity) > abs(quantity):
        tests.reverse()
    if actual and 10 * error >= actual:
        tests.append("error")
    if row["covered"]:
        tests.append("coverage")
    for offer in row["outlook"]["offers"]:
        if Decimal(offer["saving"]) > 0:
            check = {"annual": "credits", "cores": "inventory"}.get(offer["unit"], "idle")
            if check not in tests:
                tests.append(check)
    return tuple(tests or ["baseline"])


def diagnose(streams, focus):
    profiles = [profile(row) for row in streams]
    if focus in ("operations", "commitments", "forecast"):
        priority = {"error"} if focus == "forecast" else {"idle", "coverage", "inventory", "credits"}
        profiles = [tuple(sorted(options, key=lambda test: test not in priority)) for options in profiles]
    unique = list(dict.fromkeys(profiles))
    cases = {str(i): options for i, options in enumerate(unique)}
    labels = {k: dict(zip("ABCD", options)) for k, options in cases.items()}
    checks = cost_assistant.select(
        "Choose a diagnostic letter from each numbered case. "
        "The first option is ranked for this question. Choose the most actionable. For savings prefer idle capacity, prepaid credits, inventory or existing coverage, "
        "for forecast prefer large backtest error, for costs prefer usage or rate.",
        {"focus": focus, "cases": labels},
        [], cases={k: list(options) for k, options in labels.items()},
    )
    if checks:
        selected = {options: labels[k][checks[k]] for k, options in cases.items()}
        for row, options in zip(streams, profiles):
            row["diagnostic"] = selected[options]
