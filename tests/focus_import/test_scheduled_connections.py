import gzip
import io
import os
from types import SimpleNamespace
from unittest.mock import patch

import pytest

from modules.focus_import import account_sources as sources
from modules.focus_import.first_read import FirstRead, Hold, canonical
from modules.focus_import.schedule import Schedule
from modules.focus_import.schedule_sample import SampleRead
from tools.focus_approve import FIELDS, approve, fields

START = "2026-02-01T00:00:00Z"
END = "2026-03-01T00:00:00Z"


def config(p):
    result = dict.fromkeys(fields(p, False), "sample")
    result.update(start=START, end=END, account="test-" + p)
    if "prefix" in result:
        result["prefix"] = "day/"
    if "download_host" in result:
        result["download_host"] = "reports.invalid"
    if p in sources.AUTH:
        result["credentialFile"] = True
    return result


def request(base, *providers):
    return dict(
        demo=False,
        data=str(base),
        workspace="workspace",
        primary="",
        catalog=dict.fromkeys(providers, "daily"),
    )


def provision(base, p, alias="ops", *, manual=False):
    c = config(p)
    key = p + "--" + alias
    binding = approve(base, key, c, manual_start=manual)
    if binding:
        folder = base.with_name(base.name + "-focus-credentials")
        folder.mkdir(mode=0o700, exist_ok=True)
        path = folder / (key + ".json")
        store(path, binding, p)
        return path, binding
    return None, None


def store(path, binding, p, value="synthetic"):
    data = dict.fromkeys(sources.AUTH[p][0].split(), value)
    path.write_bytes(canonical(dict(binding=binding, credentials=data)))
    path.chmod(0o600)


def rows(w):
    return [
        dict(
            BillingAccountId=w.account,
            ChargePeriodStart=START,
            ChargePeriodEnd=END,
            BillingPeriodStart=START,
            BillingPeriodEnd=END,
            BilledCost="5.01",
            ServiceName="Test",
            BillingCurrency="USD",
            ConsumedQuantity="1",
            ConsumedUnit="Hours",
            x_OrganizationId="sample",
        )
        for _ in range(2)
    ]


def remote(w, url, headers=None, **options):
    if url.endswith("/token"):
        return canonical({"access_token": "synthetic"})
    if w.p == "redis":
        assert headers["x-api-key"] and headers["x-api-secret-key"]
    elif w.p == "magalu":
        assert headers["x-api-key"]
    elif not url.startswith("https://reports.invalid/"):
        assert headers["Authorization"].startswith("Bearer ")
    w.rows = rows(w)
    w.csv = lambda: SampleRead.csv(w)
    return SampleRead.request(w, url, headers, **options)


def listing(w, *_):
    w.rows = rows(w)
    w.scenario = "normal"
    return SampleRead.sample_listing(w)()


def retry(a, key):
    a.put(key, dict(a.get(key), next=0))
    a.tick()
    return a.get(key)


@pytest.mark.parametrize("p", sorted(FIELDS))
@pytest.mark.parametrize("manual", [False, True])
def test_connect_and_schedule(tmp_path, p, monkeypatch, manual):
    base = tmp_path / "data"
    base.mkdir(mode=0o700)
    path, _ = provision(base, p, manual=manual)
    if p == "gcp":
        monkeypatch.setenv("HB_SCHEDULE_GCP__OPS_CREDENTIALS", "synthetic")
    assert bool(path) == (p not in ("aws", "gcp", "oci"))
    key = p + "--ops"
    q = request(base, p)
    a = Schedule(q)
    if manual:
        a.tick()
        item = next(x for x in a.view()["items"] if x["id"] == key)
        assert item["status"] == "ready" and not item["enabled"]
        assert item["attempts"] == 0 and not a.costs()["entries"]
        with pytest.raises(Hold, match="conflict"):
            a.change(key, "start", item["revision"], "0" * 64)
        a.change(key, "start", item["revision"], item["pin"])
        with pytest.raises(Hold, match="conflict"):
            a.change(key, "start", item["revision"], item["pin"])
        assert a.get(key)["status"] == "queued"
    with (
        patch.object(FirstRead, "request", remote),
        patch("modules.focus_import.delivery_stream.bucket_reader", listing),
        patch("modules.focus_import.first_read.query", lambda w, *_: rows(w)),
    ):
        a.tick()
        if p in ("redis", "atlas", "pinecone"):
            assert a.get(key)["status"] == "report_pending"
            a.db.close()
            a = Schedule(q)
            retry(a, key)
        assert a.get(key)["status"] == "success"
        out = a.costs()["entries"][0]
        assert out["rows"] == 2
        assert out["totals"] == (
            []
            if p == "coreweave"
            else [
                [
                    "2026-02",
                    "USD",
                    "estimate" if p == "databricks" else "input",
                    "10.02",
                ]
            ]
        )
        assert b"synthetic" not in canonical([a.view(), out, a.get(key)])
        a.db.close()
        a = Schedule(q)
        if p in ("redis", "atlas", "pinecone"):
            assert retry(a, key)["status"] == "report_pending"
        assert retry(a, key)["status"] == "unchanged"
        assert a.costs()["entries"] == [out]


def test_rotation_and_scope(tmp_path, monkeypatch):
    base = tmp_path / "data"
    base.mkdir(mode=0o700)
    p = "cloudflare"
    key = p + "--ops"
    path, binding = provision(base, p)
    monkeypatch.setenv("HB_SCHEDULE_CLOUDFLARE__OPS_TOKEN", "must-not-fallback")
    a = Schedule(request(base, p))

    def changed(w, *args, **kwargs):
        assert w.key() == "synthetic"
        store(path, binding, p, "updated")
        return remote(w, *args, **kwargs)

    with patch.object(FirstRead, "request", changed):
        a.tick()
    assert a.get(key)["status"] == "identity" and not a.costs()["entries"]
    with patch.object(FirstRead, "request", remote):
        assert retry(a, key)["status"] == "success"
    assert a.worker(key, a.get(key), a.profile(key)).key() == "updated"

    def refused():
        with pytest.raises(Hold, match="identity"):
            a.worker(key, a.get(key), a.profile(key))

    store(path, binding, p, "bad\nvalue")
    refused()
    store(path, binding, "redis")
    refused()
    store(path, "wrong", p)
    refused()
    store(path, binding, p)
    other = tmp_path / "other"
    other.mkdir(mode=0o700)
    _, different = provision(other, p)
    assert different != binding
    store(path, different, p)
    refused()
    store(path, binding, p)
    if os.name != "nt":
        path.chmod(0o644)
        refused()
        path.chmod(0o600)
        linked = path.with_suffix(".alias")
        linked.hardlink_to(path)
        refused()
        path.unlink()
        path.symlink_to(linked)
        refused()
    path.unlink()
    for _ in range(4):
        state = retry(a, key)
        assert state["enabled"] and state["status"] == "identity"
    store(path, binding, p, "restored")
    with patch.object(FirstRead, "request", remote):
        assert retry(a, key)["status"] == "unchanged"


def test_waiting_and_pause(tmp_path):
    base = tmp_path / "data"
    base.mkdir(mode=0o700)
    key = "azure--ops"
    provision(base, "azure")
    a = Schedule(request(base, "azure"))
    with patch(
        "modules.focus_import.delivery_stream.bucket_reader", return_value=([], None)
    ):
        a.tick()
        for _ in range(4):
            state = retry(a, key)
            assert state["enabled"] and state["status"] == "waiting"
            assert not a.costs()["entries"]
    with patch("modules.focus_import.delivery_stream.bucket_reader", listing):
        s = retry(a, key)
        assert s["status"] == "success"
        a.change(key, "pause", s["revision"], s["pin"])
        assert retry(a, key)["status"] == "paused"


@pytest.mark.parametrize("folder", ["", "2026-02-24T10:12:30.123Z-current/"])
def test_native_monthly_export(tmp_path, folder):
    boto3 = pytest.importorskip("boto3")
    base = tmp_path / "data"
    base.mkdir(mode=0o700)
    c = config("aws")
    c.update(
        account="123456789012",
        exportArn="arn:aws:bcm-data-exports:us-east-1:123456789012:export/sales-123",
        awsExport="sales",
        prefix="cost/sales/data/billing_period=2026-02/",
    )
    key = "aws--ops"
    approve(base, key, c)
    a = Schedule(request(base, "aws"))
    meta = "cost/sales/metadata/billing_period=2026-02/sales-Manifest.json"
    part = c["prefix"] + folder + "sales-00001.csv.gz"
    doc = dict(
        exportArn=c["exportArn"],
        executionId="current",
        dataFiles=["s3://sample/" + part],
        additionalInfo={"rowCount": 2},
    )
    sample = SimpleNamespace(rows=rows(SimpleNamespace(account=c["account"])))
    data = gzip.compress(SampleRead.csv(sample))
    reads = []

    def get(Bucket, Key):
        assert Bucket == "sample" and Key in (meta, part)
        reads.append(Key)
        payload = canonical(doc) if Key == meta else data
        return {"Body": io.BytesIO(payload), "ContentLength": len(payload)}

    with patch.object(boto3, "Session") as session:
        client = session.return_value.client.return_value
        client.get_caller_identity.return_value = {
            "Account": c["account"],
            "Arn": c["principal"],
        }
        client.get_object.side_effect = get
        a.tick()
        assert a.get(key)["status"] == "success"
        assert reads == [meta, part, meta, part, meta]
        assert not client.list_objects_v2.called
        original = a.costs()
        doc["additionalInfo"]["rowCount"] = 3
        assert retry(a, key)["status"] == "partial"
        doc["dataFiles"] = ["s3://sample/other/part.csv.gz"]
        assert retry(a, key)["status"] == "scope"
        assert a.costs() == original
        doc["additionalInfo"]["rowCount"] = 2
        doc["dataFiles"] = [
            "s3://sample/" + part,
            "s3://sample/"
            + c["prefix"]
            + "2026-02-23T10:12:30.123Z-older/sales-00002.csv.gz",
        ]
        assert retry(a, key)["status"] == "scope"
        assert a.costs() == original
        assert reads[5:].count(part) == 1

@pytest.mark.parametrize("primary", ["", "123456789012"])
def test_manual_approval_rejects_reused_alias(tmp_path, primary):
    tmp_path.chmod(0o700)
    key = "cloudflare--ops"
    cfg = config("cloudflare")
    binding = approve(tmp_path, key, cfg, primary, manual_start=True)
    q = dict(request(tmp_path, "cloudflare"), primary=primary)
    a = Schedule(q)
    assert binding == sources.credential_binding(tmp_path, key, a.primary, a.profile(key))
    item = next(x for x in a.view()["items"] if x["id"] == key)
    a.change(key, "start", 0, item["pin"])
    a.db.close()
    (tmp_path / "focus-approved" / (key + ".json")).unlink()
    with pytest.raises(Hold, match="existing"):
        approve(tmp_path, key, cfg, primary, manual_start=True)


@pytest.mark.parametrize("provider,module", [("aws", "boto3"), ("oci", "oci")])
@pytest.mark.parametrize("malformed", [False, True])
def test_unusable_worker_profile_holds_before_collection(tmp_path, provider, module, malformed):
    if malformed:
        if provider == "aws":
            (tmp_path / "config").write_text("[invalid")
        else:
            (tmp_path / ".oci").mkdir()
            (tmp_path / ".oci" / "config").write_text("[missingprofile]\nregion=us-east-1\n")
    env = dict(
        HOME=str(tmp_path),
        USERPROFILE=str(tmp_path),
        AWS_CONFIG_FILE=str(tmp_path / "config"),
        AWS_SHARED_CREDENTIALS_FILE=str(tmp_path / "credentials"),
        AWS_EC2_METADATA_DISABLED="true",
    )
    with patch.dict(os.environ, env, clear=True), patch("socket.socket.connect") as connect:
        pytest.importorskip(module)
        key = provider + "--ops"
        c = config(provider)
        c.update(profile="missingprofile", account="123456789012", region="us-east-1")
        approve(tmp_path, key, c, manual_start=True)
        schedule = Schedule(request(tmp_path, provider))
        try:
            item = next(x for x in schedule.view()["items"] if x["id"] == key)
            schedule.change(key, "start", item["revision"], item["pin"])
            schedule.tick()
            assert schedule.get(key)["status"] == "identity"
            assert not schedule.costs()["entries"]
            connect.assert_not_called()
        finally:
            schedule.db.close()


@pytest.mark.parametrize("provider", ["aws", "oci"])
def test_absent_storage_profile(tmp_path, monkeypatch, provider):
    monkeypatch.setenv("HOME", str(tmp_path))
    monkeypatch.setenv("AWS_CONFIG_FILE", str(tmp_path / "config"))
    monkeypatch.setenv("AWS_SHARED_CREDENTIALS_FILE", str(tmp_path / "credentials"))
    monkeypatch.setenv("AWS_EC2_METADATA_DISABLED", "true")
    monkeypatch.delenv("OCI_CONFIG_FILE", raising=False)
    pytest.importorskip("boto3" if provider == "aws" else "oci")
    base = tmp_path / "data"
    base.mkdir(mode=0o700)
    provision(base, provider)
    schedule = Schedule(request(base, provider))
    schedule.tick()
    assert schedule.get(provider + "--ops")["status"] == "identity"
    assert not schedule.costs()["entries"]


@pytest.mark.parametrize("provider", ["aws", "oci"])
@pytest.mark.parametrize(
    "code,status,state",
    [
        ("ExpiredToken", 401, "identity"),
        ("AccessDenied", 403, "permission"),
        ("ServiceUnavailable", 503, None),
    ],
)
def test_storage_download_error(provider, code, status, state):
    from modules.focus_import.first_read import require
    from modules.focus_import.first_read_sources import bucket_reader

    if provider == "aws":
        errors = pytest.importorskip("botocore.exceptions")
        error = errors.ClientError(
            {"Error": {"Code": code, "Message": "private"}}, "GetObject"
        )
    else:
        errors = pytest.importorskip("oci.exceptions")
        error = errors.ServiceError(status, code, {}, "private")

    def download(name, limit):
        raise error

    with patch(
        "modules.focus_import.first_read_sources.open_bucket",
        return_value=(["part"], download),
    ):
        _, read = bucket_reader(SimpleNamespace(p=provider), require, None, None)
    with pytest.raises(Hold if state else type(error)) as exc:
        read("part", 100)
    if state:
        assert str(exc.value) == state
