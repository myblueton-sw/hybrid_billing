import io
from types import SimpleNamespace
from unittest.mock import patch

import pytest

from modules.focus_import.delivery_stream import inventory, parse_part, stream_objects
from modules.focus_import.first_read import Hold, canonical
from modules.focus_import.schedule import Schedule


def request(path, p="aws"):
    row = dict(
        BillingAccountId="demo-" + p + "-01",
        ChargePeriodStart="2026-01-01T00:00:00Z",
        ChargePeriodEnd="2026-01-02T00:00:00Z",
        BilledCost="0.12",
        BillingCurrency="USD",
    )
    return dict(
        demo=True,
        workspace="sample-workspace",
        primary="",
        data=str(path),
        catalog={p: "daily"},
        rows={p: [row, row.copy()]},
    )


def command(a, action):
    x = a.view()["items"][0]
    a.change(x["id"], action, x["revision"], x["pin"])


def due(a):
    p = next(iter(a.catalog))
    a.put(p, dict(a.get(p), next=0))
    a.tick()
    return a.get(p)


def test_private_scope(tmp_path):
    q = dict(request(tmp_path), demo=False, workspace="workspace", primary="owner")
    a = Schedule(q)
    folder = tmp_path / "focus-approved"
    folder.mkdir(mode=0o700)
    path = folder / "aws.json"
    c = dict(
        Schedule(request(tmp_path)).profile("aws"),
        workspace="workspace",
        ownerAccount="different",
    )
    path.write_bytes(canonical(c))
    path.chmod(0o600)
    assert a.view()["items"][0]["status"] == "approval"
    c["ownerAccount"] = "owner"
    path.write_bytes(canonical(c))
    pin = a.view()["items"][0]["pin"]
    path.write_bytes(canonical(dict(c, account="updated")))
    with pytest.raises(Hold, match="conflict"):
        a.change("aws", "start", 0, pin)
    command(a, "start")
    path.unlink()
    assert not due(a)["enabled"]


def test_recovery_archive_and_restart(tmp_path):
    q = request(tmp_path)
    a = Schedule(q)
    command(a, "start")
    a.tick()
    s = a.get("aws")
    assert s["receipt"]["rows"] == 2
    archive = a.root / "aws" / s["pin"]
    target = next(archive.glob("*.jsonl.gz"))
    a.db.close()
    a = Schedule(q)
    assert due(a)["status"] == "unchanged"
    raw = target.read_bytes()
    target.write_bytes(b"truncated")
    assert due(a)["status"] == "success"
    assert target.read_bytes() == raw
    for value in ["3", "4", "5"]:
        q["rows"]["aws"][0]["BilledCost"] = value
        assert due(a)["status"] == "success"
    assert len(list(archive.glob("*.jsonl.gz"))) == 4
    updated = dict(a.profile("aws"), end="2026-01-03T00:00:00Z")
    with patch.object(a, "profile", return_value=updated):
        assert a.view()["items"][0]["status"] == "reapprove"
        with pytest.raises(Hold):
            command(a, "run")
        command(a, "pause")
        command(a, "start")
        assert not a.get("aws").get("receipt")
        assert due(a)["status"] == "success"
        assert a.get("aws")["pin"] != s["pin"]


def test_partial_limit_and_pause_fence(tmp_path):
    q = request(tmp_path, "azure")
    a = Schedule(q)
    command(a, "start")
    receipt = due(a)["receipt"]
    command(a, "partial")
    for n in range(3):
        s = due(a)
        assert s["status"] == "partial" and s["receipt"] == receipt
        assert s["enabled"] == (n < 2)
    command(a, "start")
    assert due(a)["failures"] == 0
    release = a.release

    def paused(*args):
        command(a, "pause")
        return release(*args)

    q["rows"]["azure"][0]["BilledCost"] = "22"
    with patch.object(a, "release", paused):
        s = due(a)
        assert s["status"] == "paused" and s["receipt"]["digest"] == receipt["digest"]


def test_report_restart_and_pending_bound(tmp_path):
    q = request(tmp_path, "atlas")
    a = Schedule(q)
    command(a, "start")
    s = due(a)
    assert s["status"] == "report_pending"
    a.db.close()
    a = Schedule(q)
    assert due(a)["status"] == "success"
    assert due(a)["generation"] != s["generation"]
    with patch.object(a, "release", side_effect=Hold("report_pending")):
        for _ in range(9):
            s = due(a)
        assert not s["enabled"] and s["exhausted"]


def test_parquet_batch_budget():
    pa = pytest.importorskip("pyarrow")
    import pyarrow.parquet as pq

    f = io.BytesIO()
    pq.write_table(pa.table({"label": ["x" * 512] * 1200}), f)
    n = f.tell()
    f.seek(0)
    rows, debit = parse_part(f, n, 1 << 20)
    assert sum(1 for _ in rows) == 1200 and debit[0] >= 1200 * 512
    f.seek(0)
    with pytest.raises(Hold, match="too_large"):
        list(parse_part(f, n, 1 << 17)[0])


def test_manifest_binding_and_changed_part(tmp_path):
    worker = SimpleNamespace(
        p="aws",
        root=tmp_path,
        c=dict(prefix="day/", exportArn="sample", bucket="sample"),
    )
    key = "day/part.json"
    manifest = "day/Manifest.json"
    doc = dict(exportArn="sample", executionId="run", dataFiles=["s3://sample/" + key])
    names = [key, manifest]
    parts = iter([b'[{"a":1}]', b'[{"a":2}]'])

    def read(k, n):
        return canonical(doc) if k == manifest else next(parts)

    with pytest.raises(Hold, match="changed_delivery"):
        list(stream_objects(worker, lambda: (names, read)))
    with pytest.raises(Hold, match="scope"):
        inventory(worker, names + ["day/../part.json"], read)
    doc["dataFiles"] *= 2
    with pytest.raises(Hold, match="partial"):
        inventory(worker, names, read)


def test_killed_workers_stop_before_fourth_claim(tmp_path):
    import json
    import subprocess
    import sys
    import time

    q = request(tmp_path)
    a = Schedule(q)
    command(a, "start")
    receipt = due(a)["receipt"]
    command(a, "run")
    script = """
import json,sys,time
from modules.focus_import.schedule import Schedule
a=Schedule(json.load(sys.stdin))
def block(p,w,folder):
    (folder/'stage').write_bytes(b'partial')
    time.sleep(60)
a.release=block
a.tick()
"""
    for n in range(3):
        with subprocess.Popen(
            [sys.executable, "-c", script], stdin=subprocess.PIPE
        ) as proc:
            try:
                proc.stdin.write(json.dumps(q).encode())
                proc.stdin.close()
                deadline = time.monotonic() + 10
                while not (a.root / "aws" / "stage").exists():
                    assert proc.poll() is None and time.monotonic() < deadline
                    time.sleep(0.02)
            finally:
                if proc.poll() is None:
                    proc.kill()
                proc.wait(timeout=5)
        a.db.close()
        a = Schedule(q)
        s = a.get("aws")
        assert (
            s["status"] == "running"
            and s["attempts"] == n + 2
            and s.get("failures", 0) == n
        )
        a.tick()
        assert a.get("aws") == s
        if n < 2:
            (a.root / "aws" / "stage").unlink()
        a.put("aws", dict(s, next=0))
    a.tick()
    s = a.get("aws")
    assert s["status"] == "interrupted" and not s["enabled"] and s["exhausted"]
    assert s["attempts"] == 4 and s["receipt"] == receipt and s["failures"] == 3
    assert not (a.root / "aws" / "stage").exists()
    a.tick()
    assert a.get("aws") == s
    command(a, "start")
    s = due(a)
    assert s["status"] == "unchanged" and s["failures"] == 0 and s["enabled"]


def test_mixed_failure_limit_and_paused_lease(tmp_path):
    a = Schedule(request(tmp_path))
    command(a, "start")
    a.put("aws", dict(a.get("aws"), status="running", failures=1))
    with patch.object(a, "release", side_effect=Hold("partial")):
        s = due(a)
    assert s["failures"] == 3 and not s["enabled"]
    command(a, "start")
    a.put("aws", dict(a.get("aws"), status="running", failures=2))
    command(a, "pause")
    assert due(a)["status"] == "paused"
