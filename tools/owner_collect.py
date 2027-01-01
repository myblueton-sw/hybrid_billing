import argparse
import os
from pathlib import Path
import re
import signal
import subprocess
import sys
from threading import Event
from time import monotonic


def supervise(commands, stop, retry=30):
    children = {}
    due = {}
    try:
        while not stop.is_set():
            for name, cmd in commands.items():
                child = children.get(name)
                if child is not None:
                    if child.poll() is None:
                        continue
                    del children[name]
                    due[name] = monotonic() + retry
                    print(name, "stopped, retry scheduled", file=sys.stderr, flush=True)
                if monotonic() >= due.get(name, 0) and not stop.is_set():
                    children[name] = subprocess.Popen(
                        cmd, stdin=subprocess.DEVNULL, stdout=subprocess.DEVNULL,
                        stderr=subprocess.DEVNULL,
                    )
            stop.wait(1)
    finally:
        for child in children.values():
            if child.poll() is None:
                child.terminate()
        for child in children.values():
            try:
                child.wait(timeout=10)
            except subprocess.TimeoutExpired:
                child.kill()
                child.wait()


def main():
    args = argparse.ArgumentParser()
    args.add_argument("--reader", required=True, type=Path)
    args.add_argument("--profile", required=True)
    args.add_argument("--account", required=True)
    args.add_argument("--months", default="")
    c = args.parse_args()
    if not c.reader.is_absolute() or not c.reader.is_file() or not re.fullmatch("[0-9]{12}", c.account):
        args.error("Use an absolute path to the reader and a twelve-digit account.")
    os.umask(0o077)
    stop = Event()
    for sig in (signal.SIGINT, signal.SIGTERM):
        signal.signal(sig, lambda *_: stop.set())
    supervise({
        "reader": [c.reader, "--console", "--profile", c.profile, "--account", c.account, "--console-months", c.months],
        "workspace": [c.reader, "workspace", c.account],
    }, stop)


if __name__ == "__main__":
    main()
