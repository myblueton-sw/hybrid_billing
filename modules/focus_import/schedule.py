import gzip
import hashlib
import os
import sqlite3
import time
import zlib
from pathlib import Path

from . import account_sources as connections, primary_console
from .cost_inputs import CostInputs
from .charge_model import Controls
from .provider_period import current_month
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
        self.history = self.demo and request.get("history") is True
        self.workspace = identifier(request["workspace"])
        self.primary = request["primary"]
        require(
            (self.demo and self.workspace == "sample-workspace" and not self.primary)
            or (not self.demo and self.workspace == "workspace"),
            "scope",
        )
        self.catalog = request["catalog"]
        self.base = Path(request["data"])
        self.folder = secure_dir(self.base / "focus-schedule")
        if not self.demo and not self.primary:
            self.primary = connections.installation(self.folder)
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

        self.db.execute(
            "CREATE TABLE IF NOT EXISTS cost_inputs(provider TEXT, pin TEXT, start TEXT, revision INTEGER, body BLOB NOT NULL, PRIMARY KEY(provider,pin,start))"
        )
        self.keys = list(self.catalog)
        if self.demo:
            if request.get("multiple"):
                self.keys.extend(k + "--second" for k in self.catalog)
        else:
            named = set(connections.keys(self.base, self.catalog))
            named.update(
                k
                for (k,) in self.db.execute("SELECT provider FROM schedule")
                if connections.provider(k) in self.catalog
            )
            self.keys.extend(sorted(named.difference(self.catalog)))

    def approved(self):
        return connections.sources(
            self.base, self.catalog, self.primary, self.workspace
        )

    def profile(self, key):
        require(key in self.keys, "scope")
        p = connections.provider(key)
        if self.demo:
            acct = "demo-" + p + ("-02" if "--" in key else "-01")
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
        c = self.approved().get(key)
        require(c is not None, "approval")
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
        approved = {} if self.demo else self.approved()
        for p in self.keys:
            s = self.get(p)
            summary = {
                k: s[k] for k in ("status", "revision", "next", "enabled", "attempts")
            }
            try:
                c = self.profile(p) if self.demo else approved[p]
                cfg = connections.window(c, s.get("period"))
                if self.history:
                    from .schedule_sample import sample_window

                    cfg = sample_window(cfg, s.get("sampleIndex", 0))
                    if s.get("receipt"):
                        cfg.update(
                            {
                                k: s["receipt"][k]
                                for k in ("start", "end")
                                if k in s["receipt"]
                            }
                        )
                pin = digest(canonical(c))
                summary.update(
                    start=cfg["start"][:10],
                    end=cfg["end"][:10],
                    account=identifier(c["account"])[-4:],
                    pin=pin,
                )
                if c.get("autoStart") is True and not s["revision"]:
                    summary.update(status="queued")
                if s.get("pin", pin) != pin:
                    summary.update(status="reapprove", next=0, attempts=0)
                else:
                    summary.update(
                        {
                            k: v
                            for k, v in s.get("receipt", {}).items()
                            if k in ("parts", "rows", "bytes", "manifest", "last")
                        }
                    )
                    summary["exhausted"] = s.get("exhausted", False)
                    if (
                        self.demo
                        and not s["enabled"]
                        and s["status"] == "approval"
                        and s.get("pin") == pin
                    ):
                        summary.update(status="ready", exhausted=False)
            except Exception:
                summary.update(status="approval", next=0, enabled=False)
            out.append(dict(summary, id=p, seconds=self.interval(p)))
        return {"items": out}

    def interval(self, p):
        if self.demo:
            return 30
        return {"15m": 900, "hourly": 3600, "6h": 21600, "daily": 86400}[
            self.catalog[connections.provider(p)]
        ]

    def change(self, p, action, revision, displayed):
        require(
            p in self.keys and action in ("start", "pause", "run", "partial", "large"),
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
                    require(self.demo and connections.provider(p) in OBJECTS, "command")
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

    def sample_vercel_team(self, key, pin, config):
        from .charge_model import verified_charges

        project = config["account"] + "-project"
        first = self.db.execute(
            "SELECT c.body,r.body FROM cost_inputs c LEFT JOIN receipts r "
            "USING(provider,pin,revision) WHERE c.provider=? AND c.pin=? "
            "ORDER BY c.start LIMIT 1",
            (key, pin),
        ).fetchone()
        if first is None:
            return project
        body, raw = first
        require(raw is not None, "partial")
        receipt = decode(raw)
        token = receipt["digest"]
        require(
            len(token) == 64
            and set(token) <= set("0123456789abcdef")
            and receipt.get("projectionHash") == digest(body),
            "invalid_delivery",
        )
        folder = secure_dir(self.root / key)
        path = secure_dir(folder / pin) / (token + ".jsonl.gz")
        require(path.is_file() and not path.is_symlink(), "partial")
        teams = {
            row.get("SubAccountId")
            for _, row in verified_charges(path, receipt, config, body)
        }
        require(teams in ({"sample"}, {project}), "scope")
        return teams.pop()

    def worker(self, p, s, c):
        cfg = connections.window(c, s.get("period"))
        if self.demo:
            from .schedule_sample import SampleRead, account_rows

            base = connections.provider(p)
            if base == "vercel":
                cfg.pop("org")
                if self.history:
                    cfg["team"] = self.sample_vercel_team(p, s["pin"], c)
            if base == "redis" and not self.history:
                cfg["end"] = "2026-01-03T00:00:00Z"
            rows = self.request["rows"][base]
            if self.request.get("multiple"):
                rows = account_rows(cfg, rows)
            if self.history:
                from .schedule_sample import month_rows, sample_window

                index = s.get("sampleIndex", 0)
                cfg = sample_window(cfg, index)
                rows = month_rows(cfg, rows, index)
            return SampleRead(cfg, self.root, rows, s["scenario"])
        if c.get("credentialFile"):
            secret = connections.mounted_credentials(self.base, p, self.primary, c)
        else:
            secret = connections.credentials(p, self.workspace)
        w = FirstRead(cfg, self.root, secret)
        if "primaryConsole" in c:
            require(w.p == "aws" and w.account == self.primary, "approval")
            w.primary_delivery = primary_console.delivery(self.base, self.primary, c["primaryConsole"], cfg)
            _, cfg["inventory"], w.expected_rows, _ = w.primary_delivery
            w.children = frozenset([self.primary])
        w.local_delivery = c.get("localDelivery") is True
        return w

    def release(self, p, w, folder):
        inputs = CostInputs(w)
        controls = Controls(w.p)
        if w.p in OBJECTS:
            listing = w.sample_listing() if self.demo else None
            if hasattr(w, "primary_delivery"):
                def listing():
                    return primary_console.listing(w)
            elif not self.demo and w.local_delivery:

                def listing():
                    return connections.approved_listing(self.base, p, w.c)

            rows = stream_objects(w, listing)
        else:
            rows = w.fetch()
        count = 0
        size = 0
        h = hashlib.sha256()
        with (folder / "stage").open("wb") as file:
            with gzip.GzipFile(fileobj=file, mode="wb", mtime=0) as z:
                for r in rows:
                    w.validate_row(r)
                    inputs.add(r)
                    line = canonical(r) + b"\n"
                    count += 1
                    require(len(line) <= 4 << 20, "too_large")
                    controls.add(decode(line))
                    size += len(line)
                    require(size <= TOTAL and count <= ROWS, "too_large")
                    z.write(line)
                    h.update(line)
            file.flush()
            os.fsync(file.fileno())
        require(count, "waiting")
        return dict(
            rows=count,
            projection=inputs.data(),
            detail=controls.seal(),
            start=w.c["start"],
            end=w.c["end"],
            bytes=size,
            parts=getattr(w, "parts", 1),
            manifest=getattr(w, "manifest", False),
            digest=h.hexdigest(),
            last=int(time.time()),
        )

    def process(self, p):
        retry_after = 0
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
        if not self.demo and "period" not in s:
            try:
                if self.profile(p).get("monthly"):
                    s["period"] = current_month(connections.provider(p))
            except Exception:
                pass
        if connections.provider(p) in ("redis", "pinecone", "atlas"):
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
            retry_after = getattr(e, "retry_after", 0)
            state = (
                str(e)
                if str(e) in STATES | {"approval", "awaiting_credentials"}
                else "invalid_delivery"
            )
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
            if state == "success" and "primaryConsole" in c:
                try:
                    latest = primary_console.delivery(self.base, self.primary, c["primaryConsole"], w.c)
                    if latest != w.primary_delivery:
                        state = "waiting"
                except Hold as error:
                    state = "waiting" if str(error) == "waiting" else "approval"
                except (OSError, KeyError, ValueError, TypeError):
                    state = "approval"
            if state == "success" and c.get("credentialFile"):
                try:
                    if (
                        connections.mounted_credentials(self.base, p, self.primary, c)
                        != w.secret
                    ):
                        state = "identity"
                except Hold:
                    state = "identity"
            if state == "success":
                projection = result.pop("projection")
                old = s.get("receipt", {})
                if not intact:
                    os.replace(stage, out)
                projection_bytes = canonical(projection)
                result["projectionHash"] = digest(projection_bytes)
                result["archiveSize"] = out.stat().st_size
                result["modified"] = out.stat().st_mtime_ns
                if (
                    old.get("projectionHash") == result["projectionHash"]
                    and old.get("detail") == result["detail"]
                    and old.get("modified") == result["modified"]
                    and old.get("digest") == result["digest"]
                    and intact
                    and old.get("start") == result["start"]
                    and old.get("end") == result["end"]
                ):
                    state = "unchanged"
                else:
                    self.db.execute(
                        "INSERT INTO receipts VALUES (?,?,?,?)",
                        (
                            p,
                            s["pin"],
                            s["revision"],
                            canonical(result),
                        ),
                    )
                if state == "success" and s["scenario"] != "large":
                    self.db.execute(
                        "INSERT OR REPLACE INTO cost_inputs VALUES(?,?,?,?,?)",
                        (
                            p,
                            s["pin"],
                            s["period"] + "-01T00:00:00Z"
                            if c.get("monthly")
                            else result["start"],
                            s["revision"],
                            projection_bytes,
                        ),
                    )
                s.pop("period", None)
                s["receipt"] = result
                s.update(failures=0, polls=0, exhausted=False)
                s.pop("generation", None)
            elif state == "awaiting_credentials":
                state = "identity"
                if "generation" not in s:
                    s.pop("period", None)
            elif state == "waiting" and not self.demo and "generation" not in s:
                s.pop("period", None)
                s.update(failures=0, exhausted=False)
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
            if not s["enabled"] and "generation" not in s:
                s.pop("period", None)
            if s["scenario"] == "large":
                s.update(enabled=False, scenario="normal")
            delay = (
                (5 if self.demo else 60)
                if state == "report_pending"
                else self.interval(p)
            )
            if self.history and state in ("success", "unchanged") and s["enabled"]:
                from .schedule_sample import SAMPLE_MONTHS

                if s.get("sampleIndex", 0) < len(SAMPLE_MONTHS) - 1:
                    s["sampleIndex"] = s.get("sampleIndex", 0) + 1
                    delay = 1
            s.update(
                status=state,
                next=int(time.time()) + max(delay, retry_after) if s["enabled"] else 0,
                revision=s["revision"] + 1,
            )
            self.put(p, s)
        finally:
            self.db.rollback()
            stage.unlink(missing_ok=True)

    def costs(self, portfolio=False):
        if portfolio:
            require(self.history, "scope")
        entries = []
        budget = 7 * 1024 * 1024
        approved = {} if self.demo else self.approved()
        selected = []
        cursor = self.db.execute(
            "SELECT c.provider,c.pin,c.revision,c.body,r.body,s.body "
            "FROM cost_inputs c JOIN receipts r USING(provider,pin,revision) "
            "JOIN schedule s ON c.provider=s.provider ORDER BY c.start DESC,c.provider"
        )
        try:
            for key, pin, revision, body, receipt, state in cursor:
                if key not in self.keys or decode(state).get("pin") != pin:
                    continue
                budget -= len(body) + len(receipt) + 512
                require(budget >= 0, "too_large")
                selected.append((key, pin, revision, body, receipt))
        finally:
            cursor.close()
        for key, pin, revision, body, receipt in selected:
            if key not in self.keys:
                continue
            c = self.profile(key) if self.demo else approved.get(key)
            if not c or digest(canonical(c)) != pin or self.get(key).get("pin") != pin:
                continue
            r = decode(receipt)
            path = self.root / key / pin / (r["digest"] + ".jsonl.gz")
            if (
                path.is_symlink()
                or not path.is_file()
                or r.get("projectionHash") != digest(body)
                or path.stat().st_size != r.get("archiveSize")
                or path.stat().st_mtime_ns != r.get("modified")
            ):
                continue
            if portfolio:
                from .schedule_portfolio import allocation_input

                entries.append(allocation_input(path, r, c, body))
                continue
            entries.append(
                dict(
                    decode(body),
                    id=key,
                    revision=revision,
                    account=c["account"][-4:],
                    start=r["start"],
                    end=r["end"],
                    rows=r["rows"],
                    last=r["last"],
                )
            )
        return {"entries": entries}

    def tick(self):
        from .file_lock import exclusive_lock

        with exclusive_lock(self.root / "worker.lock"):
            if self.history:
                for key in self.keys:
                    if not self.get(key)["revision"]:
                        try:
                            self.change(
                                key, "start", 0, digest(canonical(self.profile(key)))
                            )
                        except Hold:
                            continue
            if not self.demo:
                for key, c in self.approved().items():
                    if (
                        key in self.keys
                        and c.get("autoStart") is True
                        and self.get(key)["revision"] == 0
                    ):
                        try:
                            self.change(key, "start", 0, digest(canonical(c)))
                        except Hold:
                            continue
            pending = [(self.get(k), k) for k in self.keys]
            for state, p in sorted(pending, key=lambda pair: pair[0]["next"]):
                if state["enabled"] and state["next"] <= int(time.time()):
                    self.process(p)
