import json
import logging
import os
import sys
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))

from modules.focus_import.first_read import Hold, decode
from modules.focus_import.schedule import Schedule, digest
from modules.focus_import.charge_model import PROFILE_BYTES
from modules.focus_import.cost_assistant import query_costs


def main():
    logging.disable(logging.CRITICAL)
    os.umask(0o077)
    request = decode(sys.stdin.buffer.read())
    request["multiple"] = True
    request["history"] = request["demo"]
    if request.get("profiles") != digest(PROFILE_BYTES):
        raise Hold("conflict")
    if request["action"] == "scenario":
        from modules.focus_import.group_cost import uploaded
        print(json.dumps(uploaded(request["query"])))
        return
    schedule = Schedule(request)
    if request["action"] == "query":
        print(json.dumps(query_costs(schedule, request["query"])))
        return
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
