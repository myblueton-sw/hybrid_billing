import argparse
import http.client
import json
import os
import sys
import urllib.error
import urllib.request
from pathlib import Path

API_URL = "https://api.linear.app/graphql"
REPO_ROOT = Path(__file__).resolve().parent.parent
BINDING_PATH = REPO_ROOT / ".linear.json"


class LinearError(RuntimeError):
    pass


class NoRedirect(urllib.request.HTTPRedirectHandler):
    def redirect_request(self, req, fp, code, msg, headers, newurl):
        raise LinearError("Linear redirect refused")


def load_binding():
    with BINDING_PATH.open(encoding="utf-8") as handle:
        binding = json.load(handle)
    if not isinstance(binding, dict) or not isinstance(binding.get("machines"), dict):
        raise LinearError("Invalid Linear configuration")
    for field in ("workspace", "team", "project", "keyFile", "keyFileEnv"):
        if not isinstance(binding.get(field), str) or not binding[field].strip():
            raise LinearError(f".linear.json is missing {field}")
    return binding


def load_key(binding):
    override = os.environ.get(binding["keyFileEnv"])
    path = Path(override or binding["keyFile"]).expanduser().resolve()
    if path == REPO_ROOT or REPO_ROOT in path.parents:
        raise LinearError("The Linear key file must live outside the repository")
    if not path.is_file():
        raise LinearError(f"Linear key file not found: {path}")
    key = path.read_text(encoding="utf-8").strip()
    if not key:
        raise LinearError(f"Linear key file is empty: {path}")
    if not key.isascii() or not key.isprintable() or any(c.isspace() for c in key):
        raise LinearError("Invalid Linear key file")
    return key


def verified_key():
    binding = load_binding()
    key = load_key(binding)
    Linear(binding, key).verify()
    return key


class Linear:
    def __init__(self, binding, key):
        self.binding = binding
        self.key = key
        self.team = None
        self.project_id = None

    def gql(self, query, variables=None):
        body = json.dumps({"query": query, "variables": variables or {}}).encode("utf-8")
        request = urllib.request.Request(
            API_URL,
            data=body,
            headers={"Authorization": self.key, "Content-Type": "application/json"},
        )
        try:
            opener = urllib.request.build_opener(NoRedirect())
            with opener.open(request, timeout=30) as response:
                payload = json.loads(response.read().decode("utf-8"))
        except urllib.error.HTTPError as error:
            error.close()
            raise LinearError(f"Linear HTTP {error.code}") from None
        except (OSError, http.client.HTTPException, ValueError):
            raise LinearError("Linear response unavailable or invalid") from None
        if not isinstance(payload, dict) or payload.get("errors") or not isinstance(payload.get("data"), dict):
            raise LinearError("Linear GraphQL request failed")
        return payload["data"]

    def verify(self):
        data = self.gql(
            "query($key: String!) { organization { urlKey } viewer { id name } "
            "teams(filter: {key: {eq: $key}}) { nodes { id key } } }",
            {"key": self.binding["team"]},
        )
        if data["organization"]["urlKey"] != self.binding["workspace"]:
            raise LinearError("Linear workspace mismatch")
        teams = data["teams"]["nodes"]
        if (not isinstance(teams, list) or len(teams) != 1 or teams[0]["key"] != self.binding["team"]
                or not isinstance(teams[0]["id"], str) or not teams[0]["id"].strip()):
            raise LinearError(f"Team {self.binding['team']} not found in workspace")
        self.team = teams[0]
        self.viewer = data["viewer"]
        detail = self.gql(
            "query($id: String!) { team(id: $id) { states { nodes { id name type } } "
            "projects(first: 50) { nodes { id name } pageInfo { hasNextPage } } } }",
            {"id": self.team["id"]},
        )["team"]
        if detail["projects"]["pageInfo"]["hasNextPage"] is not False:
            raise LinearError("Incomplete Linear project list")
        labels = self.gql(
            "query($id: String!) { team(id: $id) { labels(first: 100) { nodes { id name } } } }",
            {"id": self.team["id"]},
        )["team"]["labels"]
        self.team.update(states=detail["states"], projects=detail["projects"], labels=labels)
        projects = [p for p in self.team["projects"]["nodes"] if p["name"] == self.binding["project"]]
        if len(projects) != 1 or not isinstance(projects[0]["id"], str) or not projects[0]["id"].strip():
            raise LinearError(f"Project {self.binding['project']} not found in team {self.team['key']}")
        self.project_id = projects[0]["id"]
        return data

    def state_id(self, name):
        for state in self.team["states"]["nodes"]:
            if state["name"].lower() == name.lower():
                return state["id"]
        known = ", ".join(s["name"] for s in self.team["states"]["nodes"])
        raise LinearError(f"Unknown state {name!r}; team states: {known}")

    def label_id(self, name):
        for label in self.team["labels"]["nodes"]:
            if label["name"] == name:
                return label["id"]
        raise LinearError(f"Unknown label {name!r} in team {self.team['key']}")

    def issue(self, identifier):
        data = self.gql(
            "query($id: String!) { issue(id: $id) { id identifier title url description "
            "state { name } assignee { name } team { key } project { id } "
            "labels { nodes { id name } } "
            "comments(first: 50) { nodes { createdAt user { name } body } } } }",
            {"id": identifier},
        )
        issue = data.get("issue")
        if not issue:
            raise LinearError(f"{identifier} not found")
        if issue["team"]["key"] != self.team["key"]:
            raise LinearError(f"{identifier} belongs to team {issue['team']['key']}, not {self.team['key']}")
        if (issue.get("project") or {}).get("id") != self.project_id:
            raise LinearError(f"{identifier} is not in project {self.binding['project']}")
        return issue


def read_text(path):
    if path == "-":
        return sys.stdin.read()
    return Path(path).read_text(encoding="utf-8")


def machine_label(binding, machine):
    machines = binding["machines"]
    if machine not in machines:
        raise LinearError(f"Unknown machine {machine!r}; registered: {', '.join(machines)}")
    return machines[machine]


def cmd_verify(linear, args):
    data = linear.verify()
    print(json.dumps({
        "workspace": data["organization"]["urlKey"],
        "team": linear.team["key"],
        "project": linear.binding["project"],
        "viewer": data["viewer"]["name"],
    }, indent=2))


def cmd_show(linear, args):
    linear.verify()
    issue = linear.issue(args.issue)
    if not args.comments:
        issue.pop("comments", None)
    print(json.dumps(issue, indent=2, ensure_ascii=False))


def cmd_list(linear, args):
    linear.verify()
    filters = {"team": {"key": {"eq": linear.team["key"]}}, "project": {"id": {"eq": linear.project_id}}}
    if args.state:
        filters["state"] = {"name": {"eq": args.state}}
    if args.label:
        filters["labels"] = {"name": {"eq": args.label}}
    data = linear.gql(
        "query($f: IssueFilter, $n: Int) { issues(filter: $f, first: $n, orderBy: updatedAt) "
        "{ nodes { identifier title state { name } labels { nodes { name } } } } }",
        {"f": filters, "n": args.limit},
    )
    for node in data["issues"]["nodes"]:
        labels = ",".join(label["name"] for label in node["labels"]["nodes"])
        print(f"{node['identifier']}\t{node['state']['name']}\t{labels}\t{node['title']}")


def cmd_create(linear, args):
    linear.verify()
    labels = [linear.label_id(name) for name in args.label]
    payload = {
        "teamId": linear.team["id"],
        "projectId": linear.project_id,
        "title": args.title,
        "description": read_text(args.description_file),
        "stateId": linear.state_id(args.state),
        "labelIds": labels,
    }
    if args.assign_self:
        payload["assigneeId"] = linear.viewer["id"]
    data = linear.gql(
        "mutation($i: IssueCreateInput!) { issueCreate(input: $i) { success issue { identifier url } } }",
        {"i": payload},
    )
    result = data["issueCreate"]
    if not result["success"]:
        raise LinearError("issueCreate reported failure")
    print(json.dumps(result["issue"], indent=2))


def cmd_comment(linear, args):
    linear.verify()
    issue = linear.issue(args.issue)
    data = linear.gql(
        "mutation($i: CommentCreateInput!) { commentCreate(input: $i) { success comment { url } } }",
        {"i": {"issueId": issue["id"], "body": read_text(args.body_file)}},
    )
    if not data["commentCreate"]["success"]:
        raise LinearError("commentCreate reported failure")
    print(data["commentCreate"]["comment"]["url"])


def update_issue(linear, issue, payload):
    data = linear.gql(
        "mutation($id: String!, $i: IssueUpdateInput!) { issueUpdate(id: $id, input: $i) "
        "{ success issue { identifier state { name } labels { nodes { name } } } } }",
        {"id": issue["id"], "i": payload},
    )
    if not data["issueUpdate"]["success"]:
        raise LinearError("issueUpdate reported failure")
    return data["issueUpdate"]["issue"]


def cmd_state(linear, args):
    linear.verify()
    issue = linear.issue(args.issue)
    print(json.dumps(update_issue(linear, issue, {"stateId": linear.state_id(args.state)}), indent=2))


def cmd_claim(linear, args):
    linear.verify()
    issue = linear.issue(args.issue)
    wanted = machine_label(linear.binding, args.machine)
    registered = set(linear.binding["machines"].values())
    current = [label["name"] for label in issue["labels"]["nodes"] if label["name"] in registered]
    foreign = [name for name in current if name != wanted]
    if foreign:
        raise LinearError(f"{args.issue} is claimed by {', '.join(foreign)}; that machine must release it first")
    result = update_issue(linear, issue, {"addedLabelIds": [linear.label_id(wanted)]})
    print(json.dumps(result, indent=2))


def cmd_release(linear, args):
    linear.verify()
    issue = linear.issue(args.issue)
    wanted = machine_label(linear.binding, args.machine)
    names = [label["name"] for label in issue["labels"]["nodes"]]
    if wanted not in names:
        raise LinearError(f"{args.issue} is not claimed by {wanted}")
    print(json.dumps(update_issue(linear, issue, {"removedLabelIds": [linear.label_id(wanted)]}), indent=2))


def build_parser():
    parser = argparse.ArgumentParser(prog="linear_workspace.py")
    sub = parser.add_subparsers(dest="command", required=True)

    sub.add_parser("verify").set_defaults(func=cmd_verify)

    show = sub.add_parser("show")
    show.add_argument("issue")
    show.add_argument("--comments", action="store_true")
    show.set_defaults(func=cmd_show)

    listing = sub.add_parser("list")
    listing.add_argument("--state")
    listing.add_argument("--label")
    listing.add_argument("--limit", type=int, default=50)
    listing.set_defaults(func=cmd_list)

    create = sub.add_parser("create")
    create.add_argument("--title", required=True)
    create.add_argument("--description-file", required=True)
    create.add_argument("--state", default="Todo")
    create.add_argument("--label", action="append", default=[])
    create.add_argument("--assign-self", action="store_true")
    create.set_defaults(func=cmd_create)

    comment = sub.add_parser("comment")
    comment.add_argument("issue")
    comment.add_argument("--body-file", required=True)
    comment.set_defaults(func=cmd_comment)

    state = sub.add_parser("state")
    state.add_argument("issue")
    state.add_argument("state")
    state.set_defaults(func=cmd_state)

    claim = sub.add_parser("claim")
    claim.add_argument("issue")
    claim.add_argument("--machine", required=True)
    claim.set_defaults(func=cmd_claim)

    release = sub.add_parser("release")
    release.add_argument("issue")
    release.add_argument("--machine", required=True)
    release.set_defaults(func=cmd_release)
    return parser


def main(argv=None):
    args = build_parser().parse_args(argv)
    try:
        binding = load_binding()
        linear = Linear(binding, load_key(binding))
        args.func(linear, args)
    except LinearError as error:
        print(f"error: {error}", file=sys.stderr)
        return 1
    except (OSError, ValueError, KeyError, TypeError) as error:
        print(f"error: unexpected {type(error).__name__} while talking to Linear or reading local configuration", file=sys.stderr)
        return 1
    return 0


if __name__ == "__main__":
    sys.exit(main())
