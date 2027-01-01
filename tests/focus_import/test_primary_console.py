import gzip
import hashlib
import hmac
import os
from datetime import datetime, timezone
from unittest.mock import patch

import pytest

from modules.focus_import.first_read import Hold, canonical
from modules.focus_import.provider_period import bounds, utc_text
from modules.focus_import.schedule import Schedule
from tools.focus_approve import approve
from tools.owner_collect import supervise


def synthetic(root, account):
    base = root / "console"
    base.mkdir(mode=0o700)
    now = datetime.now(timezone.utc)
    m = now.strftime("%Y-%m")
    start, end = (utc_text(d) for d in bounds("aws", m))
    key = os.urandom(32)
    data = gzip.compress((
        "BillingAccountId,SubAccountId,BillingCurrency,ServiceName,BilledCost,ChargePeriodStart,ChargePeriodEnd,BillingPeriodStart,BillingPeriodEnd\n"
        f"{account},{account},USD,Compute,12.003,{start},{end},{start},{end}\n"
    ).encode())
    folder = root
    for name in ("downloads", "aws-" + account, "aws-focus", "aws_test_" + m, "1"):
        folder = folder / name
        folder.mkdir(mode=0o700)
    part = folder / "data.csv.gz"
    doc = canonical(dict(
        Workspace="workspace", Account=account, Export="test", Execution="run",
        Summary=dict(period=m, checked=now.isoformat(), revision=1, rows=1),
        parts=[dict(name=part.name, sha256=hashlib.sha256(data).hexdigest(), rows=1, kept=True)],
    ))
    for path, content in (
        (base / "aws-console.key", key),
        (base / "aws-console.json", hmac.digest(key, doc, "sha256") + doc),
        (part, data),
        (folder.parent / "ledger.json", canonical({"revisions": [{"revision": 1, "execution_id": "run"}]})),
    ):
        path.write_bytes(content)
        path.chmod(0o600)
    return base, part


def test_primary_console_delivery(tmp_path):
    account = "111122223333"
    base, part = synthetic(tmp_path, account)
    alias = "aws--primary"
    with pytest.raises(Hold):
        approve(base, alias, dict(primaryConsole=True), "111122223334")
    approve(base, alias, dict(primaryConsole=True), account)
    with pytest.raises(Hold):
        approve(base, "aws--duplicate", dict(primaryConsole=True), account)
    request = dict(demo=False, data=str(base), workspace="workspace", primary=account, catalog={"aws": "15m"})
    s = Schedule(request)
    try:
        s.tick()
        assert s.get(alias)["status"] == "success", s.get(alias)["status"]
        s.put(alias, dict(s.get(alias), next=0))
        s.tick()
        assert s.get(alias)["status"] == "unchanged"
        part.write_bytes(b"wrong")
        s.put(alias, dict(s.get(alias), next=0))
        s.tick()
        assert s.get(alias)["status"] == "changed_delivery"
        assert s.db.execute("SELECT COUNT(*) FROM receipts").fetchone()[0] == 1
        (base / "aws-console.json").write_bytes(b"invalid")
        s.put(alias, dict(s.get(alias), next=0))
        s.tick()
        assert s.get(alias)["status"] == "approval"
    finally:
        s.db.close()


def test_restart_and_stop():
    with patch("tools.owner_collect.subprocess.Popen") as start, patch("tools.owner_collect.Event") as event:
        stop = event.return_value
        stop.is_set.side_effect = [False, False, False, False, True]
        start.return_value.poll.side_effect = [1, None]
        supervise({"reader": ["reader"]}, stop, 0)
        assert start.call_count == 2
        start.return_value.terminate.assert_called_once()
