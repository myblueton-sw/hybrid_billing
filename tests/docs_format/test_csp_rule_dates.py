import datetime
import json
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
GUIDES = ROOT / "packages" / "contracts" / "onboarding" / "csp-guides.json"
MAX_AGE_DAYS = 90


def stale_steps(guides, today):
    stale = []
    for guide_id in sorted(guides["guides"]):
        for index, step in enumerate(guides["guides"][guide_id]):
            checked = datetime.date.fromisoformat(step["checked"])
            if checked > today:
                stale.append(f"{guide_id}[{index}] checked {step['checked']} is in the future")
            elif (today - checked).days > MAX_AGE_DAYS:
                stale.append(f"{guide_id}[{index}] checked {step['checked']}")
    return stale


def guides_with(*dates):
    return {"schema": 1, "guides": {"aws.example": [{"checked": d} for d in dates]}}


class CspRuleDateTests(unittest.TestCase):
    def test_no_shipped_console_label_is_older_than_ninety_days(self):
        guides = json.loads(GUIDES.read_text(encoding="utf-8"))
        self.assertEqual(stale_steps(guides, datetime.date.today()), [])

    def test_a_label_checked_exactly_ninety_days_ago_passes(self):
        self.assertEqual(stale_steps(guides_with("2026-09-08"), datetime.date(2026, 12, 7)), [])

    def test_a_label_checked_ninety_one_days_ago_fails(self):
        self.assertEqual(
            stale_steps(guides_with("2026-09-07"), datetime.date(2026, 12, 7)),
            ["aws.example[0] checked 2026-09-07"],
        )

    def test_every_stale_step_is_named_in_order(self):
        self.assertEqual(
            stale_steps(guides_with("2026-12-01", "2025-01-01", "2024-06-30"), datetime.date(2026, 12, 7)),
            ["aws.example[1] checked 2025-01-01", "aws.example[2] checked 2024-06-30"],
        )

    def test_a_date_checked_on_the_injected_day_passes(self):
        self.assertEqual(stale_steps(guides_with("2026-12-07"), datetime.date(2026, 12, 7)), [])

    def test_a_date_after_today_fails(self):
        self.assertEqual(
            stale_steps(guides_with("2026-12-08"), datetime.date(2026, 12, 7)),
            ["aws.example[0] checked 2026-12-08 is in the future"],
        )

    def test_a_malformed_date_fails_loudly(self):
        with self.assertRaises(ValueError):
            stale_steps(guides_with("7 Dec 2026"), datetime.date(2026, 12, 7))


if __name__ == "__main__":
    unittest.main()
