import re
import subprocess
import sys
from pathlib import PurePosixPath


def git(*args):
    return subprocess.check_output(["git", *args])


def product(path):
    if str(path) in ("go.mod", "go.sum", "go.work"):
        return True
    if path.parts[0] not in {"apps", "modules", "packages", "deploy", "migrations", "tools"}:
        return False
    if path.suffix.lower() in {".md", ".mdx", ".rst"}:
        return False
    if {"tests", "__tests__", "testdata"} & set(path.parts[:-1]):
        return False
    if path.parts[:2] == ("tools", "design"):
        return False
    if path.name.startswith("test_") and path.suffix == ".py":
        return False
    return not re.search(r"(_test\.go|_test\.py|\.(test|spec)\.[^.]+|-qa\.m[jt]s|-mutants\.py)$", path.name)


def body(oid):
    if not oid.strip("0"):
        return ""
    text = git("cat-file", "blob", oid).decode("utf-8-sig").replace("\r\n", "\n")
    text = re.sub(r"\A---\n.*?\n---(?:\n|$)", "", text, count=1, flags=re.S)
    text = re.sub(r"<!--.*?-->", "", text, flags=re.S)
    return "".join(text.split())


def check(base):
    ancestor = git("merge-base", base, "HEAD").strip().decode()
    fields = iter(git("diff", "--raw", "--no-abbrev", "--no-renames", "-z", ancestor, "HEAD", "--").split(b"\0"))
    changed = False
    edits = set()
    for header in fields:
        if not header:
            break
        _, mode, before, after, _ = header.decode().split()
        path = PurePosixPath(next(fields).decode(errors="surrogateescape"))
        changed |= product(path)
        if path.parts[:2] == ("docs", "wiki") and path.suffix == ".md" and mode.startswith("100"):
            current = body(after)
            if current and current != body(before):
                edits.add(current)
    if edits:
        tree = git("ls-tree", "-rz", ancestor, "--", "docs/wiki/")
        for entry in tree.split(b"\0"):
            if entry.endswith(b".md"):
                meta, _ = entry.split(b"\t", 1)
                mode, _, oid = meta.split()
                if mode.startswith(b"100"):
                    edits.discard(body(oid.decode()))
    if changed and not edits:
        sys.exit("Product changes require a relevant body update in docs/wiki/*.md in this PR.")
    print("Wiki body updated." if edits else "No product paths changed.")


if __name__ == "__main__":
    check(sys.argv[1])
