import json

from jev_hook import handle


def main():
    event = {
        "hook_event_name": "UserPromptSubmit",
        "session_id": "setup-smoke",
        "prompt": "Review a synthetic database schema migration for billing tenant isolation.",
    }
    result = handle(event)
    context = result["hookSpecificOutput"]["additionalContext"]
    if "JEV recommendation:" not in context:
        print(json.dumps({"status": "failed", "context": context}, ensure_ascii=False))
        raise SystemExit(1)
    print(json.dumps(result, ensure_ascii=False))


if __name__ == "__main__":
    main()
