import argparse
import os

from linear_workspace import REPO_ROOT, LinearError, verified_key


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("agent", choices=["codex", "claude"])
    parser.add_argument("args", nargs=argparse.REMAINDER)
    args = parser.parse_args()
    env = os.environ.copy()
    env["HYBRID_BILLING_LINEAR_API_KEY"] = verified_key()
    os.chdir(REPO_ROOT)
    os.execvpe(args.agent, [args.agent, *args.args], env)


if __name__ == "__main__":
    try:
        main()
    except LinearError as exc:
        raise SystemExit(str(exc)) from None
    except (OSError, ValueError, KeyError, TypeError, RuntimeError):
        raise SystemExit("Check the Linear configuration and agent installation.") from None
