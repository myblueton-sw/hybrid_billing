import argparse
import os

from linear_workspace import ROOT, credential, verify_binding


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("agent", choices=["codex", "claude"])
    parser.add_argument("args", nargs=argparse.REMAINDER)
    args = parser.parse_args()
    verify_binding()
    env = os.environ.copy()
    env["HYBRID_BILLING_LINEAR_API_KEY"] = credential()
    os.chdir(ROOT)
    os.execvpe(args.agent, [args.agent, *args.args], env)


if __name__ == "__main__":
    try:
        main()
    except RuntimeError as exc:
        raise SystemExit(str(exc)) from None
