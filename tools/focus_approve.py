import argparse
import os
import re
import sys
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))

from modules.focus_import import account_sources as sources
from modules.focus_import.first_read import (
    FirstRead,
    Hold,
    canonical,
    decode,
    put_once,
    require,
)
from modules.focus_import.schedule import OBJECTS, secure_dir
from modules.focus_import.file_lock import exclusive_lock

FIELDS = {
    "aws": "profile principal exportArn",
    "azure": "tenant client storage",
    "oci": "profile",
    "gcp": "project location view max_bytes",
    "atlas": "invoice download_host",
    "grafana": "org",
    "pinecone": "org download_host",
    "vercel": "team",
    "ibm": "enterprise",
    "snowflake": "org_account user role warehouse",
    "databricks": "host view warehouse",
    "cloudflare": "",
    "coreweave": "",
    "magalu": "",
    "redis": "",
    "alibaba": "",
    "nebius": "",
    "stackit": "",
    "ovh": "",
    "tencent": "",
    "huawei": "",
}
AUTH = {
    "aws": "",
    "oci": "",
    "gcp": "CREDENTIALS",
    "atlas": "CLIENT_ID CLIENT_SECRET",
    "pinecone": "CLIENT_ID CLIENT_SECRET",
    "redis": "ACCOUNT_KEY USER_KEY",
    "ibm": "API_KEY",
}


def fields(provider, local):
    if local:
        require(provider == "aws", "scope")
        return ["account", "prefix", "inventory"]
    return (
        ["account"]
        + (["bucket", "region", "prefix"] if provider in OBJECTS else [])
        + FIELDS[provider].split()
    )


def approve(base, key, c, primary=""):
    require(base.is_dir(), "storage")
    sources.private(base)
    p = sources.provider(key)
    require(p in FIELDS and re.fullmatch("[a-z0-9]+--[a-z0-9]{1,32}", key), "scope")
    require(isinstance(c, dict), "configuration")
    needed = set(fields(p, c.get("localDelivery") is True))
    require(
        needed <= c.keys()
        and not set(c)
        - needed
        - {"localDelivery", "monthly", "start", "end", "inventory", "closedPrefix"},
        "configuration",
    )
    require(all(c[k] for k in needed), "configuration")
    require(
        all(
            type(c[k]) is bool
            for k in ["localDelivery", "monthly", "closedPrefix"]
            if k in c
        ),
        "configuration",
    )
    cfg = dict(c, approved=True, autoStart=True, provider=p, workspace="workspace")
    folder = secure_dir(base / "focus-schedule")
    owner = primary or sources.installation(folder)
    effective = sources.window(cfg)
    FirstRead(effective, folder, {"HB_FOCUS_WORKSPACE": "workspace"})
    approved = secure_dir(base / "focus-approved")
    with exclusive_lock(folder / "approve.lock"):
        active = sources.keys(base, FIELDS)
        require(key not in active and len(active) < 256, "existing")
        for alias in active:
            if sources.provider(alias) == p:
                prev = sources.definition(base, alias, owner, "workspace")
                require(prev["account"] != cfg["account"], "duplicate")
        payload = canonical(dict(cfg, connection=key, ownerAccount=owner))
        require(len(payload) <= 131072, "too_large")
        put_once(approved / (key + ".json"), payload)


def main():
    os.umask(0o077)
    ap = argparse.ArgumentParser()
    ap.add_argument("--data", type=Path, required=True)
    ap.add_argument("--connection", required=True)
    ap.add_argument("--approve", action="store_true", required=True)
    ap.add_argument("--paired", action="store_true")
    args = ap.parse_args()
    key = args.connection
    p = sources.provider(key)
    require(p in FIELDS, "scope")
    if sys.stdin.isatty():
        c = {field: input(field + ": ").strip() for field in fields(p, False)}
        if args.paired:
            c["ownerAccount"] = input(
                "Existing installation owner account (12 digits): "
            ).strip()
        if p not in ("atlas", "grafana") and (
            "prefix" not in c or "{month}" in c["prefix"]
        ):
            c["monthly"] = True
        else:
            for field in ("start", "end"):
                c[field] = input(field + " (UTC timestamp): ").strip()
    else:
        c = decode(sys.stdin.buffer.read(131073))
    primary = c.pop("ownerAccount") if args.paired else ""
    if args.paired:
        require(re.fullmatch("[0-9]{12}", primary), "scope")
    approve(args.data, key, c, primary)
    auth = AUTH.get(p, "ACCESS_ID SECRET" if p in OBJECTS and p != "azure" else "TOKEN")
    if auth and not c.get("localDelivery"):
        print(
            "Worker environment:",
            *[
                "HB_SCHEDULE_" + key.upper().replace("--", "__") + "_" + k
                for k in auth.split()
            ],
        )
    print(
        "Approved for automatic collection. Check the first verified delivery in the console."
    )


if __name__ == "__main__":
    try:
        main()
    except Hold as exc:
        sys.exit("Approval rejected: " + str(exc))
    except Exception:
        sys.exit("Check the installation directory, required fields and UTC window.")
