import argparse
import json
from pathlib import Path
import subprocess
import sys


ROOT = Path(__file__).resolve().parents[1]


def command():
    return [
        "claude", "--print", "--agent", "independent-reviewer",
        "--tools", "Read,Glob,Grep", "--permission-mode", "default",
        "--strict-mcp-config", "--mcp-config", '{"mcpServers":{}}',
        "--no-session-persistence", "--output-format", "json",
        "--max-budget-usd", "2",
    ]


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("brief", type=Path)
    args = parser.parse_args()
    brief = args.brief.resolve()
    if not brief.is_relative_to(ROOT) or not brief.is_file():
        parser.error("Brief must be an existing file inside this repository.")
    prompt = brief.read_text()
    if len(prompt) > 30000:
        parser.error("Keep the review brief under 30,000 characters.")
    try:
        result = subprocess.run(command(), input=prompt, cwd=ROOT, text=True, capture_output=True, timeout=240)
    except subprocess.TimeoutExpired:
        raise SystemExit("Claude review timed out; no approval recorded.") from None
    except FileNotFoundError:
        raise SystemExit("Claude CLI is not installed.") from None
    try:
        output = json.loads(result.stdout)
    except ValueError:
        raise SystemExit("Claude returned no valid JSON result; check authentication and CLI setup.") from None
    if result.returncode or not isinstance(output, dict) or output.get("is_error") or not isinstance(output.get("result"), str) or not output["result"].strip():
        raise SystemExit("Claude review failed; no approval recorded.")
    print(json.dumps({"status": "review_returned", "result": output.get("result"),
                      "model_usage": output.get("modelUsage", {}),
                      "total_cost_usd": output.get("total_cost_usd")}, ensure_ascii=False, indent=2))


if __name__ == "__main__":
    main()
