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


def test_two_accounts_replacement_and_scope(tmp_path):
    q = dict(request(tmp_path), multiple=True)
    for i, row in enumerate(q["rows"]["aws"]):
        row.update(
            BillingPeriodStart="2026-01-01T00:00:00Z",
            BillingPeriodEnd="2026-02-01T00:00:00Z",
            ServiceName=str(i),
        )
    q["rows"]["aws"][0]["BilledCost"] = "-0.111111111111111111"
    a = Schedule(q)
    for item in a.view()["items"]:
        a.change(item["id"], "start", 0, item["pin"])
    a.tick()
    entries = a.costs()["entries"]
    assert [x["id"] for x in entries] == ["aws", "aws--second"]
    assert entries[0]["totals"] == [["2026-01", "USD", "input", "0.008888888888888889"]]
    assert due(a)["status"] == "unchanged"
    assert a.costs()["entries"] == entries
    q["rows"]["aws"][1].update(ServiceName="0", BilledCost="0")
    assert due(a)["status"] == "success"
    current = a.costs()["entries"]
    assert len(current[0]["services"]) == 1 and current[1] == entries[1]
    assert current[0]["totals"][0][-1] == "-0.111111111111111111"
    assert a.db.execute("SELECT COUNT(*) FROM receipts").fetchone()[0] == 3
    target = next((a.root / "aws--second").glob("*/*.jsonl.gz"))
    target.write_bytes(b"broken")
    assert a.costs()["entries"] == current[:1]


def test_approved_private_source_automatic_start_and_revoke(tmp_path):
    from tools.focus_approve import approve
    from modules.focus_import.schedule import digest

    tmp_path.chmod(0o700)
    q = dict(request(tmp_path), demo=False, workspace="workspace")
    key = "aws--team1"
    folder = tmp_path / "focus-deliveries"
    folder.mkdir(mode=0o700)
    (folder / key).mkdir(mode=0o700)
    path = folder / key / "part.json"
    payload = canonical(q["rows"]["aws"])
    path.write_bytes(payload)
    path.chmod(0o600)
    cfg = dict(
        account="demo-aws-01",
        start="2026-01-01T00:00:00Z",
        end="2026-01-02T00:00:00Z",
        localDelivery=True,
        inventory={"day/part.json": digest(payload)},
        prefix="day/",
    )
    approve(tmp_path, key, cfg)
    with pytest.raises(Hold, match="duplicate"):
        approve(tmp_path, "aws--duplicate", cfg)
    a = Schedule(q)
    a.tick()
    assert a.get(key)["status"] == "success"
    assert a.costs()["entries"][0]["totals"] == [["", "USD", "unassigned", "0.24"]]
    item = a.view()["items"][-1]
    a.change(key, "pause", item["revision"], item["pin"])
    a = Schedule(q)
    a.tick()
    assert a.get(key)["status"] == "paused"
    approval = tmp_path / "focus-approved" / (key + ".json")
    raw = approval.read_bytes()
    approval.write_bytes(raw.replace(b"demo-aws-01", b"demo-aws-02"))
    assert not a.costs()["entries"]
    assert a.view()["items"][-1]["status"] == "reapprove"
    approval.unlink()
    assert not a.costs()["entries"]


def test_scoped_credentials_and_months(monkeypatch):
    from modules.focus_import.account_sources import credentials, window

    monkeypatch.setenv("HB_SCHEDULE_GCP__OPS_CREDENTIALS", "a")
    assert credentials("gcp--ops", "workspace")["HB_FOCUS_CREDENTIALS"] == "a"
    with pytest.raises(Hold, match="identity"):
        credentials("gcp--finance", "workspace")
    c = window(
        dict(provider="azure", monthly=True, prefix="billing/{month}/"), "2026-12"
    )
    assert c["end"] == "2027-01-01T00:00:00Z" and c["prefix"] == "billing/2026-12/"


def test_inputs_exclusions():
    from modules.focus_import.cost_inputs import CostInputs

    sample = dict(
        BillingPeriodStart="2026-01-01T00:00:00Z",
        BillingPeriodEnd="2026-02-01T00:00:00Z",
        BilledCost="0.02",
    )
    for key, kind in (("aws", "input"), ("databricks", "estimate"), ("coreweave", "")):
        inputs = CostInputs(SimpleNamespace(p=key))
        for code in ("USD", "KRW"):
            inputs.add(dict(sample, BillingCurrency=code))
        assert inputs.data()["totals"] == (
            [["2026-01", code, kind, "0.02"] for code in ("KRW", "USD")] if kind else []
        )


@pytest.mark.parametrize("owner", ["123456789012", "12"])
def test_interactive_paired_approval(tmp_path, monkeypatch, owner):
    from tools import focus_approve
    from modules.focus_import.first_read import decode

    tmp_path.chmod(0o700)
    argv = [
        "focus_approve",
        "--data",
        str(tmp_path),
        "--connection",
        "cloudflare--ops",
        "--approve",
        "--paired",
    ]
    monkeypatch.setattr("sys.argv", argv)
    with (
        patch("sys.stdin.isatty", return_value=True),
        patch("builtins.input", side_effect=["account1", owner]),
    ):
        if len(owner) != 12:
            with pytest.raises(Hold, match="scope"):
                focus_approve.main()
            assert not (tmp_path / "focus-approved").exists()
            return
        focus_approve.main()
    cfg = decode((tmp_path / "focus-approved" / "cloudflare--ops.json").read_bytes())
    assert cfg["ownerAccount"] == owner and cfg["account"] == "account1"


def test_scheduled_filter_uses_distinct_account_workloads(tmp_path):
    q = dict(request(tmp_path), multiple=True)
    q["catalog"] = dict.fromkeys(("aws", "azure", "oci", "alibaba"), "daily")
    q["rows"] = {p: request(tmp_path, p)["rows"][p] for p in q["catalog"]}
    for rows in q["rows"].values():
        for row in rows:
            row.update(
                ConsumedQuantity="1", PricingQuantity="1", ContractedUnitPrice="0.12"
            )
    a = Schedule(q)
    for item in a.view()["items"]:
        key = item["id"]
        c = a.profile(key)
        w = a.worker(key, a.get(key), c)
        assert w.rows[0]["BillingAccountId"] == c["account"]
        assert w.rows[0]["ContractedUnitPrice"] == "0.12"
        assert w.rows[0]["ConsumedQuantity"] == w.rows[0]["PricingQuantity"]
        a.change(key, "start", 0, item["pin"])
    a.tick()
    before = a.costs()["entries"]
    assert len(before) == 8
    assert len({x["totals"][0][-1] for x in before}) == 8
    assert all(r["BilledCost"] == "0.12" for rows in q["rows"].values() for r in rows)
    for x in before:
        key = x["id"]
        a.put(key, dict(a.get(key), next=0))
    a.tick()
    assert a.costs()["entries"] == before


@pytest.mark.parametrize("provider", ["aws", "grafana", "ibm", "atlas"])
def test_demo_calendar_replaces_day_and_preserves_pause(tmp_path, provider):
    q = dict(request(tmp_path, provider), multiple=True)
    for row in q["rows"][provider]:
        row.update(
            BillingPeriodStart="2026-01-01T00:00:00Z",
            BillingPeriodEnd="2026-02-01T00:00:00Z",
            ServiceName="sample",
        )
    a = Schedule(q)
    command(a, "start")
    a.tick()
    if provider == "atlas":
        due(a)
    assert a.costs()["entries"][0]["rows"] == 2
    a.db.close()
    a = Schedule(dict(q, history=True))
    for _ in range(8):
        due(a)
    selected = [r for r in a.costs()["entries"] if r["id"] == provider]
    assert [x["start"][:7] for x in selected] == [
        "2026-02",
        "2026-01",
        "2025-12",
        "2025-11",
    ]
    assert [x["rows"] for x in selected] == [56, 62, 62, 60]
    assert all(x["totals"][0][0] == x["start"][:7] for x in selected)
    assert len({x["totals"][0][-1] for x in selected}) == 4
    command(a, "pause")
    a.tick()
    assert a.get(provider)["status"] == "paused"
    assert [r for r in a.costs()["entries"] if r["id"] == provider] == selected
    if provider == "aws":
        command(a, "large")
        a.tick()
        assert a.get(provider)["receipt"]["rows"] == 50002
        assert not a.get(provider)["enabled"]
        assert [r for r in a.costs()["entries"] if r["id"] == provider] == selected


def test_portfolio_archive_read_releases_sqlite_writer(tmp_path):
    q = dict(request(tmp_path), multiple=True, history=True)
    for row in q["rows"]["aws"]:
        row.update(
            BillingPeriodStart="2026-01-01T00:00:00Z",
            BillingPeriodEnd="2026-02-01T00:00:00Z",
            ServiceName="sample",
        )
    reader = Schedule(q)
    reader.tick()
    writer = Schedule(q)
    writer.db.execute("PRAGMA busy_timeout=100")

    def collect(path, receipt, config, body):
        writer.put("aws", dict(writer.get("aws"), next=0))
        return receipt["digest"]

    with patch("modules.focus_import.schedule_portfolio.allocation_input", collect):
        entries = reader.costs(portfolio=True)["entries"]
    assert len(entries) == 2
    assert writer.get("aws")["next"] == 0


def test_portfolio_focus_dimensions(tmp_path):
    q = dict(request(tmp_path), multiple=True, history=True)
    for i, row in enumerate(q["rows"]["aws"]):
        row.update(
            BillingPeriodStart="2026-01-01T00:00:00Z",
            BillingPeriodEnd="2026-02-01T00:00:00Z",
            ServiceName="EC2", ConsumedUnit="Hours", ConsumedQuantity=str(i + 1),
            SubAccountId="demo-aws-01-project",
            ResourceId="demo-aws-01-node-" + str(i),
            Tags='{"environment":"demo","team":"' + ["search", "sales"][i] + '"}',
        )
    reader = Schedule(q)
    for _ in range(5):
        due(reader)
    entries = reader.costs(portfolio=True)["entries"]
    months = {r["month"] for r in entries if r["account"] == "demo-aws-01"}
    assert months == {"2025-11", "2025-12", "2026-01", "2026-02"}
    for item in entries:
        dims = item["Dimensions"]
        assert item["Tags"] == {"environment": "demo"}
        assert {g["Tags"]["team"] for g in dims} == {"search", "sales"}
        assert len(dims) == 2 and sum(g["Quantity"] for g in dims) == item["quantity"]
        assert dims[1]["Quantity"] == 2 * dims[0]["Quantity"]
        assert all(g["SubAccount"] == item["account"] + "-project" for g in dims)
        assert all(g["Resource"].startswith(item["account"] + "-node-") for g in dims)


@pytest.mark.parametrize("provider", ["redis", "vercel"])
def test_demo_resume_after_old_hold(tmp_path, provider):
    schedule = Schedule(request(tmp_path, provider))
    command(schedule, "start")
    held = dict(schedule.get(provider), enabled=False, status="approval", next=0)
    schedule.put(provider, held)
    assert schedule.view()["items"][0]["status"] == "ready"
    assert schedule.get(provider) == held
    schedule.put(provider, dict(held, pin="0" * 64))
    assert schedule.view()["items"][0]["status"] == "reapprove"
    schedule.put(provider, {k: v for k, v in held.items() if k != "pin"})
    assert schedule.view()["items"][0]["status"] == "approval"
    schedule.put(provider, held)
    command(schedule, "start")
    assert schedule.get(provider)["enabled"]


@pytest.mark.parametrize("legacy", [True, False])
def test_vercel_history_keeps_project_across_restarts(tmp_path, legacy):
    q = dict(request(tmp_path, "vercel"), multiple=True, history=True)
    for row in q["rows"]["vercel"]:
        row.update(
            BillingPeriodStart="2026-01-01T00:00:00Z",
            BillingPeriodEnd="2026-02-01T00:00:00Z",
            ServiceName="Functions",
            ConsumedUnit="Invocations",
            ConsumedQuantity="3",
        )
    schedule = Schedule(q)
    if legacy:
        with patch.object(schedule, "sample_vercel_team", return_value="sample"):
            schedule.tick()
    else:
        schedule.tick()
    schedule.db.close()
    schedule = Schedule(q)
    for _ in range(4):
        for key in schedule.keys:
            schedule.put(key, dict(schedule.get(key), next=0))
        schedule.tick()
    items = schedule.costs(portfolio=True)["entries"]
    assert len(items) == 8
    for entry in items:
        expected = "sample" if legacy else entry["account"] + "-project"
        assert {g["SubAccount"] for g in entry["Dimensions"]} == {expected}
    for key in schedule.keys:
        assert schedule.get(key)["status"] == "unchanged"
    schedule.db.execute("DELETE FROM receipts WHERE provider='vercel'")
    with pytest.raises(Hold, match="partial"):
        schedule.sample_vercel_team(
            "vercel", schedule.get("vercel")["pin"], schedule.profile("vercel")
        )
