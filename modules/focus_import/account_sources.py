import hashlib
import os
import stat
import re
from datetime import datetime, timezone
from secrets import token_hex

from .first_read import (
    Hold,
    bounded,
    canonical,
    decode,
    identifier,
    put_once,
    require,
    timestamp,
)


def provider(key):
    return key.partition("--")[0]


def private(path):
    require(
        not path.is_symlink() and (os.name == "nt" or path.stat().st_mode & 0o077 == 0),
        "approval",
    )


def keys(base, catalog):
    folder = base / "focus-approved"
    if not folder.exists():
        return []
    private(folder)
    found = []
    for path in folder.glob("*.json"):
        key = path.stem
        if provider(key) in catalog and re.fullmatch(
            r"[a-z0-9]+(?:--[a-z0-9]{1,32})?", key
        ):
            found.append(key)
            require(len(found) <= 256, "too_large")
    return sorted(found)


def definition(base, key, owner, workspace):
    path = base / "focus-approved" / (key + ".json")
    private(path.parent)
    private(path)
    require(path.is_file() and path.stat().st_size <= 131072, "approval")
    c = decode(path.read_bytes())
    require(
        c.pop("ownerAccount") == owner
        and c["workspace"] == workspace
        and c["provider"] == provider(key)
        and c["approved"] is True
        and c.pop("connection", provider(key)) == key,
        "approval",
    )
    identifier(c["account"])
    return c


def sources(base, catalog, owner, workspace):
    found = {}
    seen = set()
    conflicts = set()
    for key in keys(base, catalog):
        try:
            c = definition(base, key, owner, workspace)
        except (OSError, Hold, ValueError, KeyError, TypeError, AttributeError):
            continue
        pair = (c["provider"], c["account"])
        if pair in seen:
            conflicts.add(pair)
        seen.add(pair)
        found[key] = c
    return {
        k: c for k, c in found.items() if (c["provider"], c["account"]) not in conflicts
    }


def window(c, period=None):
    cfg = dict(c)
    cfg.pop("autoStart", None)
    cfg.pop("credentialFile", None)
    local = cfg.pop("localDelivery", False)
    if cfg.pop("monthly", False):
        require(
            not local
            and "inventory" not in cfg
            and cfg["provider"] not in ("atlas", "grafana"),
            "period",
        )
        start = (
            datetime.strptime(period, "%Y-%m").replace(tzinfo=timezone.utc)
            if period
            else datetime.now(timezone.utc).replace(
                day=1, hour=0, minute=0, second=0, microsecond=0
            )
        )
        end = start.replace(
            year=start.year + int(start.month == 12), month=start.month % 12 + 1
        )
        cfg.update(
            start=start.isoformat().replace("+00:00", "Z"),
            end=end.isoformat().replace("+00:00", "Z"),
        )
        if "prefix" in cfg:
            require("{month}" in cfg["prefix"], "scope")
            cfg["prefix"] = cfg["prefix"].replace("{month}", start.strftime("%Y-%m"))
    require(timestamp(cfg["start"]) < timestamp(cfg["end"]), "period")
    return cfg


def credentials(key, workspace):
    tag = "HB_SCHEDULE_" + key.upper().replace("--", "__") + "_"
    secret = {
        "HB_FOCUS_" + k[len(tag) :]: v
        for k, v in os.environ.items()
        if k.startswith(tag)
    }
    if key.startswith("gcp--"):
        require(secret.get("HB_FOCUS_CREDENTIALS"), "identity")
    secret["HB_FOCUS_WORKSPACE"] = workspace
    return secret


def approved_listing(base, key, config):
    require(config["provider"] == "aws" and config.get("inventory"), "approval")
    directory = base / "focus-deliveries" / key
    private(directory.parent)
    private(directory)
    prefix = config["prefix"]
    paths = {}
    for name in config["inventory"]:
        require(
            name.startswith(prefix)
            and re.fullmatch(r"[a-zA-Z0-9_-][a-zA-Z0-9._-]*", name[len(prefix) :]),
            "scope",
        )
        paths[name] = directory / name[len(prefix) :]

    def read(name, n):
        path = paths[name]
        private(path)
        require(path.is_file(), "partial")
        with path.open("rb") as f:
            return bounded(f, n)

    return list(paths), read


def installation(folder):
    path = folder / "installation"
    if not path.exists():
        try:
            put_once(path, token_hex(16).encode())
        except Hold:
            if not path.exists():
                raise
    private(path)
    value = path.read_text()
    require(re.fullmatch("[a-f0-9]{32}", value), "scope")
    return value


AUTH = {
    "atlas": ("CLIENT_ID CLIENT_SECRET", "TOKEN"),
    "pinecone": ("CLIENT_ID CLIENT_SECRET", "TOKEN"),
    "redis": ("ACCOUNT_KEY USER_KEY",),
    "ibm": ("API_KEY", "TOKEN"),
    **{
        p: ("ACCESS_ID SECRET",)
        for p in "alibaba huawei nebius ovh stackit tencent".split()
    },
    **{
        p: ("TOKEN",)
        for p in "azure cloudflare coreweave databricks grafana magalu snowflake vercel".split()
    },
}


def credential_binding(base, key, owner, config):
    instance = installation(base / "focus-schedule")
    return hashlib.sha256(canonical([instance, owner, key, config])).hexdigest()


def mounted_credentials(base, key, owner, config):
    base = base.absolute()
    directory = base.with_name(base.name + "-focus-credentials")
    path = directory / (key + ".json")
    try:
        private(directory)
        require(os.name == "nt" or directory.stat().st_uid == os.geteuid(), "identity")
        private(path)
        before = path.lstat()
        require(stat.S_ISREG(before.st_mode), "identity")
        with path.open("rb") as stream:
            info = os.fstat(stream.fileno())
            require(
                os.path.samestat(info, before)
                and info.st_nlink == 1
                and (
                    os.name == "nt"
                    or (info.st_uid == os.geteuid() and not info.st_mode & 0o077)
                ),
                "identity",
            )
            bundle = decode(bounded(stream, 65536))
        require(isinstance(bundle, dict) and set(bundle) == {"binding", "credentials"})
        require(bundle["binding"] == credential_binding(base, key, owner, config))
        values = bundle["credentials"]
        require(
            isinstance(values, dict)
            and any(
                set(values) == set(group.split()) for group in AUTH[config["provider"]]
            )
        )
        require(
            all(
                isinstance(v, str)
                and v.strip()
                and not any(ch in v for ch in "\x00\r\n")
                for v in values.values()
            )
        )
        return {
            "HB_FOCUS_WORKSPACE": config["workspace"],
            **{"HB_FOCUS_" + name: value for name, value in values.items()},
        }
    except FileNotFoundError:
        raise Hold("awaiting_credentials") from None
    except (Hold, KeyError, ValueError, OSError, TypeError, RecursionError):
        raise Hold("identity") from None
