import hashlib
import hmac
import re
from datetime import datetime, timedelta, timezone

from .account_sources import private
from .first_read import Hold, bounded, decode, require, timestamp


def read(path, limit=65536):
    private(path)
    require(path.is_file(), "scope")
    with path.open("rb") as stream:
        return bounded(stream, limit)


def receipt(base, account):
    require(re.fullmatch("[0-9]{12}", account), "approval")
    private(base.parent)
    private(base)
    try:
        key = read(base / "aws-console.key", 32)
        raw = read(base / "aws-console.json", 1 << 20)
    except FileNotFoundError:
        raise Hold("waiting") from None
    require(
        len(key) == 32
        and hmac.compare_digest(raw[:32], hmac.digest(key, raw[32:], "sha256")),
        "approval",
    )
    doc = decode(raw[32:])
    require(
        doc["Workspace"] == "workspace"
        and doc["Account"] == account
        and re.fullmatch("[a-zA-Z0-9_-]{1,128}", doc["Export"]),
        "scope",
    )
    summary = doc["Summary"]
    now = datetime.now(timezone.utc)
    require(
        summary["period"] == now.strftime("%Y-%m")
        and timedelta(0) <= now - timestamp(summary["checked"]) <= timedelta(minutes=20),
        "waiting",
    )
    pin = hashlib.sha256(key + doc["Export"].encode()).hexdigest()
    return doc, pin


def delivery(base, account, pin, cfg):
    doc, identity = receipt(base, account)
    require(hmac.compare_digest(identity, pin), "approval")
    summary = doc["Summary"]
    period, rev = summary["period"], summary["revision"]
    require(period == cfg["start"][:7], "waiting")
    folder = base.parent
    for segment in ("downloads", "aws-" + account, "aws-focus", "aws_" + doc["Export"] + "_" + period):
        folder = folder / segment
        private(folder)
    revisions = decode(read(folder / "ledger.json"))["revisions"]
    require(
        0 < rev == len(revisions)
        and revisions[-1] == {"revision": rev, "execution_id": doc["Execution"]},
        "waiting",
    )
    directory = folder / str(rev)
    private(directory)
    parts = doc.get("parts") or []
    require(0 < len(parts) <= 128 and summary["rows"] > 0, "partial")
    inventory = {}
    for part in parts:
        name = part["name"]
        require(
            part["kept"] is True
            and re.fullmatch(r"[A-Za-z0-9_-][A-Za-z0-9_.-]*\.csv\.gz", name)
            and re.fullmatch("[a-f0-9]{64}", part["sha256"]),
            "scope",
        )
        inventory[cfg["prefix"] + name] = part["sha256"]
    require(len(inventory) == len(parts) and sum(p["rows"] for p in parts) == summary["rows"], "partial")
    return directory, inventory, summary["rows"], doc["Execution"]


def listing(worker):
    folder, inventory, _, _ = worker.primary_delivery

    def fetch(name, limit):
        require(name in inventory, "scope")
        return read(folder / name[len(worker.c["prefix"]):], limit)

    return list(inventory), fetch
