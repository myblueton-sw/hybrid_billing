import json
import logging
import os
import sys

from modules.focus_import.first_read import FirstRead, Hold


def main():
    logging.disable(logging.CRITICAL)
    try:
        config = json.load(sys.stdin)
        worker = FirstRead(config, os.environ["HB_FOCUS_PRIVATE_DIR"])
        result = worker.first()
        print(json.dumps(result))
        return 0
    except Hold as exc:
        state = str(exc)
    except ImportError:
        state = "missing_sdk"
    except Exception:
        state = "check_configuration_or_response"
    print(json.dumps({"state": state}))
    return 1


if __name__ == "__main__":
    sys.exit(main())
