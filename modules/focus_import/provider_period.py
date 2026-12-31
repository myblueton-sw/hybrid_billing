from datetime import datetime, timedelta, timezone
from zoneinfo import ZoneInfo


def zone(provider):
    if provider == "vercel":
        return ZoneInfo("America/Los_Angeles")
    if provider in ("huawei", "tencent"):
        return timezone(timedelta(hours=8))
    return timezone.utc


def current_month(provider, now=None):
    local = (now or datetime.now(timezone.utc)).astimezone(zone(provider))
    if provider == "pinecone":
        local = local.replace(day=1) - timedelta(days=1)
    return local.strftime("%Y-%m")


def following(start):
    return start.replace(
        year=start.year + int(start.month == 12), month=start.month % 12 + 1
    )


def bounds(provider, period):
    start = datetime.strptime(period, "%Y-%m").replace(tzinfo=zone(provider))
    return start, following(start)


def utc_text(date):
    return date.astimezone(timezone.utc).isoformat().replace("+00:00", "Z")


def month_label(provider, start, end, local_brazil=False):
    local = start.astimezone(
        timezone(-timedelta(hours=3)) if local_brazil else zone(provider)
    )
    if local.day == 1 and local.time() == datetime.min.time():
        boundary = following(local)
        if end == boundary or (
            provider == "huawei" and end == boundary - timedelta(seconds=1)
        ):
            return local.strftime("%Y-%m")
    if (
        start.day == 1
        and start.time() == datetime.min.time()
        and end == following(start)
    ):
        return start.strftime("%Y-%m")
    return ""


def expand_prefix(prefix, start, end):
    last = end - timedelta(days=1)
    for token, value in {
        "{month}": start.strftime("%Y-%m"),
        "{yyyymm}": start.strftime("%Y%m"),
        "{yyyy/mm}": start.strftime("%Y/%m"),
        "{yyyymmdd-yyyymmdd}": start.strftime("%Y%m%d-") + last.strftime("%Y%m%d"),
    }.items():
        prefix = prefix.replace(token, value)
    return prefix
