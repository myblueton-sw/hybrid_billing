import json
import logging
import os
import sys
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))

from modules.focus_import.first_read import Hold, decode
from modules.focus_import.schedule import Schedule


def main():
    logging.disable(logging.CRITICAL)
    os.umask(0o077)
    request = decode(sys.stdin.buffer.read())
    request["multiple"] = True
    request["history"] = request["demo"]
    schedule = Schedule(request)
    if request["action"] in ("costs", "portfolio"):
        print(json.dumps(schedule.costs(request["action"] == "portfolio")))
        return
    if request["action"] == "tick":
        schedule.tick()
        return
    if request["action"] != "view":
        schedule.change(
            request["provider"], request["action"], request["revision"], request["pin"]
        )
    print(json.dumps(schedule.view()))


if __name__ == "__main__":
    try:
        main()
    except Hold as e:
        sys.exit(3 if str(e) == "conflict" else 2)
    except Exception:
        sys.exit(1)
