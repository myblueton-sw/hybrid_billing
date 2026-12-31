import getpass
import argparse
import re
import subprocess

from jev_hook import ACCOUNT, SERVICE


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--provider", choices=["jev", "linear"], default="jev")
    provider = parser.parse_args().provider
    service = SERVICE if provider == "jev" else "hybrid_billing.linear"
    value = getpass.getpass(provider.upper() + " API key (hidden): ")
    if not re.fullmatch(r"[A-Za-z0-9_-]{20,256}", value):
        raise SystemExit("Unexpected API key format; nothing saved.")
    command = f'add-generic-password -U -a {ACCOUNT} -s {service} -w {value}\n'
    result = subprocess.run(["/usr/bin/security", "-i"], input=command, text=True, capture_output=True, timeout=30)
    check = subprocess.run(
        ["/usr/bin/security", "find-generic-password", "-a", ACCOUNT, "-s", service, "-w"],
        capture_output=True, text=True, timeout=5,
    )
    if result.returncode or check.returncode or check.stdout.strip() != value:
        raise SystemExit("Keychain save failed; credential details suppressed.")
    print(provider.upper() + " credential saved and verified in macOS Keychain.")


if __name__ == "__main__":
    main()
