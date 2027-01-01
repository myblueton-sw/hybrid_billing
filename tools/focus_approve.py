import argparse
import os
import re
import sys
from contextlib import closing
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
from modules.focus_import.schedule import OBJECTS, Schedule, secure_dir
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


def fields(provider, local):
    if local:
        require(provider == "aws", "scope")
        return ["account", "prefix", "inventory"]
    return (
        ["account"]
        + (["bucket", "region", "prefix"] if provider in OBJECTS else [])
        + FIELDS[provider].split()
    )


def approve(base, key, c, primary="", *, manual_start=False):
    require(base.is_dir(), "storage")
    sources.private(base)
    p = sources.provider(key)
    require(p in FIELDS and re.fullmatch("[a-z0-9]+--[a-z0-9]{1,32}", key), "scope")
    require(isinstance(c, dict), "configuration")
    if c.get("primaryConsole") is True:
        from modules.focus_import.primary_console import receipt

        require(p == "aws" and set(c) == {"primaryConsole"} and primary, "configuration")
        _, pin = receipt(base, primary)
        c = dict(primaryConsole=pin, account=primary, monthly=True, prefix="primary/{month}/")
        needed = set(c)
    else:
        needed = set(fields(p, c.get("localDelivery") is True))
    if p == "vercel" and "org" in c:
        needed.remove("team")
        needed.add("org")
    if p in ("aws", "oci") and "subAccounts" in c:
        needed.add("subAccounts")
    if p == "ibm" and "ibmEndpoint" in c:
        needed.add("ibmEndpoint")
    require(
        needed <= c.keys()
        and not set(c)
        - needed
        - {
            "localDelivery",
            "monthly",
            "start",
            "end",
            "inventory",
            "closedPrefix",
            "credentialFile",
            "awsExport",
        },
        "configuration",
    )
    require(all(c[k] for k in needed), "configuration")
    require(
        all(
            type(c[k]) is bool
            for k in ["localDelivery", "monthly", "closedPrefix", "credentialFile"]
            if k in c
        ),
        "configuration",
    )
    if "credentialFile" in c:
        require(c["credentialFile"] and p in sources.AUTH, "configuration")
    if "awsExport" in c:
        require(
            p == "aws" and not c.get("localDelivery") and not c.get("inventory"),
            "configuration",
        )
    require(type(manual_start) is bool, "configuration")
    cfg = dict(
        c, approved=True, autoStart=not manual_start, provider=p, workspace="workspace"
    )
    folder = secure_dir(base / "focus-schedule")
    owner = primary or sources.installation(folder)
    effective = sources.window(cfg)
    FirstRead(effective, folder, {"HB_FOCUS_WORKSPACE": "workspace"})
    if cfg.get("credentialFile"):
        binding = sources.credential_binding(base, key, owner, cfg)
    if "awsExport" in c:
        from modules.focus_import.first_read_sources import export_manifest

        export_manifest(effective, require)
    approved = secure_dir(base / "focus-approved")
    with exclusive_lock(folder / "approve.lock"):
        active = sources.keys(base, FIELDS)
        require(key not in active and len(active) < 256, "existing")
        if manual_start:
            schedule = Schedule(
                dict(
                    demo=False,
                    data=str(base),
                    workspace="workspace",
                    primary=primary,
                    catalog={p: "daily"},
                )
            )
            with closing(schedule.db):
                require(schedule.get(key)["revision"] == 0, "existing")
        for alias in active:
            if sources.provider(alias) == p:
                prev = sources.definition(base, alias, owner, "workspace")
                require(prev["account"] != cfg["account"], "duplicate")
        payload = canonical(dict(cfg, connection=key, ownerAccount=owner))
        require(len(payload) <= 131072, "too_large")
        put_once(approved / (key + ".json"), payload)
    if cfg.get("credentialFile"):
        return binding


def main():
    os.umask(0o077)
    ap = argparse.ArgumentParser()
    ap.add_argument("--data", type=Path, required=True)
    ap.add_argument("--connection", required=True)
    ap.add_argument("--approve", action="store_true", required=True)
    ap.add_argument("--paired", action="store_true")
    ap.add_argument("--primary-console", action="store_true")
    ap.add_argument(
        "--manual-start",
        action="store_true",
        help="Approve a new source and wait for explicit activation in the console",
    )
    ap.add_argument(
        "--credential-file",
        action="store_true",
        help="Read rotating credentials from the private sibling directory DATA-focus-credentials",
    )
    ap.add_argument(
        "--aws-export",
        help="Name of the AWS Data Export for the approved monthly data prefix",
    )
    args = ap.parse_args()
    key = args.connection
    p = sources.provider(key)
    require(p in FIELDS, "scope")
    if args.primary_console:
        require(args.paired and p == "aws", "scope")
        owner = input("Existing installation owner account (12 digits): ").strip() if sys.stdin.isatty() else decode(sys.stdin.buffer.read(131073))["ownerAccount"]
        c = dict(primaryConsole=True, ownerAccount=owner)
    elif sys.stdin.isatty():
        c = {field: input(field + ": ").strip() for field in fields(p, False)}
        if args.paired:
            c["ownerAccount"] = input(
                "Existing installation owner account (12 digits): "
            ).strip()
        if p != "atlas" and ("prefix" not in c or "{" in c["prefix"]):
            c["monthly"] = True
        else:
            for field in ("start", "end"):
                c[field] = input(field + " (UTC timestamp): ").strip()
    else:
        c = decode(sys.stdin.buffer.read(131073))
    primary = c.pop("ownerAccount") if args.paired else ""
    if args.paired:
        require(re.fullmatch("[0-9]{12}", primary), "scope")
    if args.credential_file:
        c["credentialFile"] = True
    if args.aws_export:
        c["awsExport"] = args.aws_export
    binding = approve(args.data, key, c, primary, manual_start=args.manual_start)
    if args.manual_start:
        print("Approved. Select this account in Add connection to start collection.")
    if binding:
        print("Credential file:", key + ".json", "binding:", binding)
        print("Credential fields:", " or ".join(sources.AUTH[p]))
        return
    auth = (
        sources.AUTH[p][0]
        if p in sources.AUTH
        else ("CREDENTIALS" if p == "gcp" else "")
    )
    if auth and not c.get("localDelivery"):
        print(
            "Worker environment:",
            *[
                "HB_SCHEDULE_" + key.upper().replace("--", "__") + "_" + k
                for k in auth.split()
            ],
        )
    if not args.manual_start:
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
