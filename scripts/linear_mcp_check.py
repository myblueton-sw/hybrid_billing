import http.client
import json
import urllib.request

from linear_workspace import LinearError, NoRedirect, verified_key


ENDPOINT = "https://mcp.linear.app/mcp"
LIMIT = 4 * 1024 * 1024


def messages(response):
    if response.headers.get("Content-Type", "").split(";")[0].strip().lower() != "text/event-stream":
        body = response.read(LIMIT + 1)
        if len(body) > LIMIT:
            raise LinearError("MCP response too large")
        yield json.loads(body)
        return
    remaining = LIMIT
    data = []
    while True:
        line = response.readline(remaining + 1)
        remaining -= len(line)
        if remaining < 0:
            raise LinearError("MCP stream too large")
        if line.startswith(b"data:"):
            data.append(line[5:].strip())
        if not line.strip() and data:
            yield json.loads(b"\n".join(data))
            data = []
        if not line:
            return


def main():
    key = verified_key()
    opener = urllib.request.build_opener(urllib.request.ProxyHandler({}), NoRedirect())
    headers = {"Authorization": "Bearer " + key, "Content-Type": "application/json",
               "Accept": "application/json, text/event-stream"}

    def request(payload):
        req = urllib.request.Request(ENDPOINT, data=json.dumps(payload).encode(), headers=headers)
        with opener.open(req, timeout=20) as response:
            if payload["method"] == "initialize" and response.headers.get("Mcp-Session-Id"):
                headers["Mcp-Session-Id"] = response.headers["Mcp-Session-Id"]
            if "id" not in payload:
                if response.status != 202:
                    raise LinearError("MCP initialization notification refused")
                return
            for data in messages(response):
                if not isinstance(data, dict) or data.get("jsonrpc") != "2.0":
                    raise LinearError("Invalid MCP response")
                if type(data.get("id")) is int and data["id"] == payload["id"]:
                    if "error" in data or not isinstance(data.get("result"), dict):
                        raise LinearError("MCP request failed")
                    return data["result"]
            raise LinearError("Missing matching MCP response")

    initialized = request({"jsonrpc": "2.0", "id": 1, "method": "initialize", "params": {
        "protocolVersion": "2025-03-26", "capabilities": {},
        "clientInfo": {"name": "hybrid-billing-setup", "version": "1.0"}}})
    if initialized.get("protocolVersion") != "2025-03-26":
        raise LinearError("Unsupported MCP protocol version")
    headers["MCP-Protocol-Version"] = initialized["protocolVersion"]
    request({"jsonrpc": "2.0", "method": "notifications/initialized"})
    listed = request({"jsonrpc": "2.0", "id": 2, "method": "tools/list"})
    tools = listed.get("tools")
    if not isinstance(tools, list) or not tools or not all(
        isinstance(t, dict) and isinstance(t.get("name"), str) and t["name"].strip() for t in tools
    ):
        raise LinearError("MCP tool discovery failed")
    print(json.dumps({"status": "connected", "tool_count": len(tools)}))


if __name__ == "__main__":
    try:
        main()
    except LinearError as exc:
        raise SystemExit(str(exc)) from None
    except (OSError, ValueError, KeyError, TypeError, RuntimeError, http.client.HTTPException):
        raise SystemExit("Check the Linear configuration and MCP connection.") from None
