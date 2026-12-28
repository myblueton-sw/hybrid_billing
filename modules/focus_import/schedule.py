import gzip
import hashlib
import os
import sqlite3
import time
import zlib
from pathlib import Path

from .delivery_stream import TOTAL, ROWS, stream_objects
from .first_read import FirstRead, Hold, canonical, decode, identifier, require

FAILURE_LIMIT = 3
OBJECTS = set("aws azure oci alibaba huawei ovh nebius stackit tencent".split())
STATES = set(
    "identity permission waiting partial changed_delivery report_pending reconcile_submission too_large scope period invalid_delivery report_failed".split()
)


def digest(data):
    return hashlib.sha256(data).hexdigest()


def secure_dir(folder):
    require(not folder.is_symlink(), "scope")
    folder.mkdir(exist_ok=True, mode=0o700)
    require(
        folder.is_dir() and (os.name == "nt" or not folder.stat().st_mode & 0o077),
        "scope",
    )
    return folder


def verified(path, result):
    if path.is_symlink() or not path.is_file():
        return False
    h = hashlib.sha256()
    size = 0
    try:
        with gzip.open(path, "rb") as stream:
            while block := stream.read(65536):
                size += len(block)
                if size > result["bytes"]:
                    return False
                h.update(block)
    except (OSError, EOFError, zlib.error):
        return False
    return size == result["bytes"] and h.hexdigest() == result["digest"]


class Schedule:
    def __init__(self, request):
        self.request = request
        self.demo = request["demo"]
        self.workspace = identifier(request["workspace"])
        self.primary = request["primary"]
        require(
            (self.demo and self.workspace == "sample-workspace" and not self.primary)
            or (not self.demo and self.workspace == "workspace" and self.primary),
            "scope",
        )
        self.catalog = request["catalog"]
        self.base = Path(request["data"])
        self.folder = secure_dir(self.base / "focus-schedule")
        binding = digest(canonical([self.workspace, self.primary]))
        self.root = secure_dir(self.folder / binding)
        self.db = sqlite3.connect(
            self.root / "control.db", timeout=5, isolation_level=None
        )
        self.db.execute(
            "CREATE TABLE IF NOT EXISTS schedule (provider TEXT PRIMARY KEY, body BLOB NOT NULL)"
        )
        self.db.execute(
            "CREATE TABLE IF NOT EXISTS receipts (provider TEXT, pin TEXT, revision INTEGER, body BLOB NOT NULL, PRIMARY KEY(provider,pin,revision))"
        )
        self.db.execute("PRAGMA synchronous=FULL")

    def profile(self, p):
        require(p in self.catalog, "scope")
        if self.demo:
            acct = "demo-" + p + "-01"
            c = dict(
                provider=p,
                account=acct,
                approved=True,
                workspace=self.workspace,
                start="2026-01-01T00:00:00Z",
                end="2026-02-01T00:00:00Z" if p == "ibm" else "2026-01-02T00:00:00Z",
                prefix="day/",
                bucket="sample",
                exportArn="sample",
                team="sample",
                invoice="sample",
                org=acct,
                enterprise="sample",
                download_host="reports.invalid",
            )
            return c
        folder = self.base / "focus-approved"
        path = folder / (p + ".json")
        require(
            not folder.is_symlink() and not path.is_symlink() and path.is_file(),
            "approval",
        )
        require(
            os.name == "nt"
            or not (path.stat().st_mode | folder.stat().st_mode) & 0o077,
            "approval",
        )
        require(path.stat().st_size <= 131072, "approval")
        c = decode(path.read_bytes())
        require(
            c.pop("ownerAccount") == self.primary
            and c["workspace"] == self.workspace
            and c["provider"] == p
            and c["approved"] is True,
            "approval",
        )
        return c

    def get(self, p):
        row = self.db.execute(
            "SELECT body FROM schedule WHERE provider=?", (p,)
        ).fetchone()
        return (
            decode(row[0])
            if row
            else dict(
                revision=0,
                status="ready",
                next=0,
                attempts=0,
                enabled=False,
                scenario="normal",
            )
        )

    def put(self, p, s):
        self.db.execute(
            "INSERT OR REPLACE INTO schedule VALUES (?,?)", (p, canonical(s))
        )
        self.db.commit()

    def view(self):
        out = []
        for p in self.catalog:
            s = self.get(p)
            summary = {
                k: s[k] for k in ("status", "revision", "next", "enabled", "attempts")
            }
            try:
                c = self.profile(p)
                pin = digest(canonical(c))
                summary.update(
                    start=c["start"][:10],
                    end=c["end"][:10],
                    account=identifier(c["account"])[-4:],
                    pin=pin,
                )
                if s.get("pin", pin) != pin:
                    summary.update(status="reapprove", next=0, attempts=0)
                else:
                    summary.update(
                        {k: v for k, v in s.get("receipt", {}).items() if k != "digest"}
                    )
                    summary["exhausted"] = s.get("exhausted", False)
            except Exception:
                summary.update(status="approval", next=0, enabled=False)
            out.append(dict(summary, id=p, seconds=self.interval(p)))
        return {"items": out}

    def interval(self, p):
        if self.demo:
            return 30
        return {"15m": 900, "hourly": 3600, "6h": 21600, "daily": 86400}[
            self.catalog[p]
        ]

    def change(self, p, action, revision, displayed):
        require(
            p in self.catalog
            and action in ("start", "pause", "run", "partial", "large"),
            "command",
        )
        self.db.execute("BEGIN IMMEDIATE")
        try:
            s = self.get(p)
            require(type(revision) is int and s["revision"] == revision, "conflict")
            if action == "pause":
                require(s["enabled"], "command")
                s.update(enabled=False, status="paused", next=0)
            else:
                c = self.profile(p)
                pin = digest(canonical(c))
                require(displayed == pin, "conflict")
                if s.get("pin", pin) != pin:
                    require(action == "start" and not s["enabled"], "approval")
                    s = dict(revision=revision, enabled=False, attempts=0)
                if not s["enabled"]:
                    s.update(failures=0, polls=0, exhausted=False)

                if action in ("partial", "large"):
                    require(self.demo and p in OBJECTS, "command")
                elif action == "start":
                    require(not s["enabled"], "command")
                elif action == "run":
                    require(
                        s["enabled"]
                        and s["status"] not in ("running", "report_pending"),
                        "command",
                    )
                s.update(
                    enabled=True,
                    status="queued",
                    next=int(time.time()),
                    pin=pin,
                    scenario=action if action in ("large", "partial") else "normal",
                )
            s["revision"] += 1
            self.put(p, s)
        except BaseException:
            self.db.rollback()
            raise

    def worker(self, p, s, c):
        if self.demo:
            from .schedule_sample import SampleRead

            return SampleRead(c, self.root, self.request["rows"][p], s["scenario"])
        tag = "HB_SCHEDULE_" + p.upper() + "_"
        secret = {
            "HB_FOCUS_" + k[len(tag) :]: v
            for k, v in os.environ.items()
            if k.startswith(tag)
        }
        secret["HB_FOCUS_WORKSPACE"] = self.workspace
        return FirstRead(c, self.root, secret)

    def release(self, p, w, folder):
        if p in OBJECTS:
            rows = stream_objects(w, w.sample_listing() if self.demo else None)
        else:
            rows = w.fetch()
        count = 0
        size = 0
        h = hashlib.sha256()
        with (folder / "stage").open("wb") as file:
            with gzip.GzipFile(fileobj=file, mode="wb", mtime=0) as z:
                for r in rows:
                    w.validate_row(r)
                    line = canonical(r) + b"\n"
                    count += 1
                    size += len(line)
                    require(size <= TOTAL and count <= ROWS, "too_large")
                    z.write(line)
                    h.update(line)
            file.flush()
            os.fsync(file.fileno())
        require(count, "waiting")
        return dict(
            rows=count,
            bytes=size,
            parts=getattr(w, "parts", 1),
            manifest=getattr(w, "manifest", False),
            digest=h.hexdigest(),
            last=int(time.time()),
        )

    def process(self, p):
        self.db.execute("BEGIN IMMEDIATE")
        s = self.get(p)
        now = int(time.time())
        if not s["enabled"] or s["next"] > now:
            self.db.rollback()
            return
        if s["status"] == "running":
            s["failures"] = s.get("failures", 0) + 1
            if s["failures"] >= FAILURE_LIMIT:
                s.update(
                    status="interrupted",
                    enabled=False,
                    exhausted=True,
                    next=0,
                    revision=s["revision"] + 1,
                    scenario="normal",
                )
                self.put(p, s)
                (secure_dir(self.root / p) / "stage").unlink(missing_ok=True)
                return
        s.update(
            status="running",
            next=now + 600,
            attempts=s["attempts"] + 1,
            revision=s["revision"] + 1,
        )
        if p in ("redis", "pinecone", "atlas"):
            s.setdefault("generation", s["revision"])
        self.put(p, s)
        folder = secure_dir(self.root / p)
        stage = folder / "stage"
        try:
            c = self.profile(p)
            require(s["pin"] == digest(canonical(c)), "approval")
            w = self.worker(p, s, c)
            if "generation" in s:
                w.root = secure_dir(w.root / ("run-" + str(s["generation"])))
            result = self.release(p, w, folder)
            archive = secure_dir(folder / s["pin"])
            out = archive / (result["digest"] + ".jsonl.gz")
            intact = verified(out, result)
            state = "success"
        except Hold as e:
            state = str(e) if str(e) in STATES | {"approval"} else "invalid_delivery"
        except ImportError:
            state = "sdk"
        except Exception:
            state = "failed"
        self.db.execute("BEGIN IMMEDIATE")
        try:
            if self.get(p)["revision"] != s["revision"]:
                self.db.rollback()
                return
            try:
                if digest(canonical(self.profile(p))) != s["pin"]:
                    state = "approval"
            except Exception:
                state = "approval"
            if state == "success":
                old = s.get("receipt", {})
                if not intact:
                    os.replace(stage, out)
                if old.get("digest") == result["digest"] and intact:
                    state = "unchanged"
                else:
                    self.db.execute(
                        "INSERT INTO receipts VALUES (?,?,?,?)",
                        (
                            p,
                            s["pin"],
                            s["revision"],
                            canonical(dict(result, start=c["start"], end=c["end"])),
                        ),
                    )
                s["receipt"] = result
                s.update(failures=0, polls=0, exhausted=False)
                s.pop("generation", None)
            elif state == "approval":
                s["enabled"] = False
            else:
                if state == "report_failed":
                    s.pop("generation", None)
                if state == "report_pending":
                    s["polls"] = s.get("polls", 0) + 1
                else:
                    s["failures"] = s.get("failures", 0) + 1
                if (
                    s.get("failures", 0) >= FAILURE_LIMIT
                    or s.get("polls", 0) >= 10
                    or state == "reconcile_submission"
                ):
                    s.update(enabled=False, exhausted=True)
            if s["scenario"] == "large":
                s.update(enabled=False, scenario="normal")
            delay = (
                (5 if self.demo else 60)
                if state == "report_pending"
                else self.interval(p)
            )
            s.update(
                status=state,
                next=int(time.time()) + delay if s["enabled"] else 0,
                revision=s["revision"] + 1,
            )
            self.put(p, s)
        finally:
            self.db.rollback()
            stage.unlink(missing_ok=True)

    def tick(self):
        from .file_lock import exclusive_lock

        with exclusive_lock(self.root / "worker.lock"):
            for p in sorted(self.catalog, key=lambda k: self.get(k)["next"]):
                self.process(p)
