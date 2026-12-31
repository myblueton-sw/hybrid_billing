import json
import urllib.request

from linear_workspace import NoRedirect, credential, verify_binding


def main():
    verify_binding()
    opener = urllib.request.build_opener(urllib.request.ProxyHandler({}), NoRedirect())
    headers = {"Authorization": "Bearer " + credential(), "Content-Type": "application/json", "Accept": "application/json, text/event-stream"}

    def request(payload):
        req = urllib.request.Request("https://mcp.linear.app/mcp", data=json.dumps(payload).encode(), headers=headers)
        with opener.open(req, timeout=20) as response:
            if response.headers.get("Mcp-Session-Id"):
                headers["Mcp-Session-Id"] = response.headers["Mcp-Session-Id"]
            raw = response.read().decode()
        if raw.startswith("event:") or raw.startswith("data:"):
            for line in raw.splitlines():
                if line.startswith("data:"):
                    data = json.loads(line[5:])
                    if data.get("id") == payload.get("id"):
                        return data
            raise RuntimeError("MCP stream returned no response")
        return json.loads(raw) if raw else {}

    initialized = request({"jsonrpc": "2.0", "id": 1, "method": "initialize", "params": {"protocolVersion": "2025-03-26", "capabilities": {}, "clientInfo": {"name": "hybrid-billing-setup", "version": "1.0"}}})
    if "error" in initialized:
        raise SystemExit("MCP initialization failed")
    headers["MCP-Protocol-Version"] = initialized["result"]["protocolVersion"]
    request({"jsonrpc": "2.0", "method": "notifications/initialized"})
    listed = request({"jsonrpc": "2.0", "id": 2, "method": "tools/list"})
    if "error" in listed:
        raise SystemExit("MCP tool discovery failed")
    tools = [t["name"] for t in listed["result"]["tools"]]
    print(json.dumps({"status": "connected", "server": initialized["result"].get("serverInfo"), "tools": tools}, indent=2))


if __name__ == "__main__":
    main()
