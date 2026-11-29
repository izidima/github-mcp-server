#!/usr/bin/env python3
"""Drive github-mcp-server over stdio JSON-RPC.

Usage (from repo root):
  driver.py [--fake] [--bin PATH] [--] <step> [<step> ...]
Steps:
  list                      tools/list, prints tool names (count first)
  call:<tool>[:<json-args>] tools/call, prints the result JSON
Extra server flags go after `--`, e.g. -- --toolsets=repos --read-only.

--fake  starts a local fake GitHub (GHES-style /api/v3/) on 127.0.0.1 and
        points the server at it with --gh-host; no network or real token.
        Every request it receives is printed to stderr as `fake-github: ...`.
Without --fake, GITHUB_PERSONAL_ACCESS_TOKEN must be set (real api.github.com).
"""
import json, os, subprocess, sys, threading
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

FAKE_USER = {"login": "octo-fake", "id": 1, "name": "Fake Octocat",
             "html_url": "http://fake/octo-fake", "type": "User",
             "public_repos": 3, "followers": 0, "following": 0,
             "created_at": "2020-01-01T00:00:00Z"}

class Fake(BaseHTTPRequestHandler):
    def _send(self, code, body, headers=None):
        data = json.dumps(body).encode()
        self.send_response(code)
        self.send_header("Content-Type", "application/json")
        self.send_header("X-OAuth-Scopes", "repo, read:org")
        for k, v in (headers or {}).items():
            self.send_header(k, v)
        self.send_header("Content-Length", str(len(data)))
        self.end_headers()
        self.wfile.write(data)
    def do_GET(self):
        print(f"fake-github: GET {self.path} auth={self.headers.get('Authorization','')[:12]}...", file=sys.stderr)
        path = self.path.split("?")[0]
        if path == "/api/v3/user":
            return self._send(200, FAKE_USER)
        if path.startswith("/api/v3/repos/"):
            parts = path.split("/")
            if len(parts) == 6:  # /api/v3/repos/{owner}/{repo}
                return self._send(200, {"id": 7, "name": parts[5], "full_name": f"{parts[4]}/{parts[5]}",
                                        "owner": {"login": parts[4]}, "private": False,
                                        "default_branch": "main"})
        self._send(404, {"message": "Not Found (fake-github has no route)"})
    do_POST = do_GET
    def do_HEAD(self):  # startup token-scope probe reads X-OAuth-Scopes
        print(f"fake-github: HEAD {self.path}", file=sys.stderr)
        self.send_response(200)
        self.send_header("X-OAuth-Scopes", "repo, read:org")
        self.end_headers()
    def log_message(self, *a):
        pass

def main(argv):
    fake, binp, extra = False, "./github-mcp-server", []
    if "--" in argv:
        i = argv.index("--"); extra = argv[i + 1:]; argv = argv[:i]
    steps = []
    it = iter(argv)
    for a in it:
        if a == "--fake": fake = True
        elif a == "--bin": binp = next(it)
        else: steps.append(a)
    if not steps:
        steps = ["list"]

    env = dict(os.environ)
    cmd = [binp, "stdio"]
    if fake:
        srv = ThreadingHTTPServer(("127.0.0.1", 0), Fake)
        threading.Thread(target=srv.serve_forever, daemon=True).start()
        cmd += [f"--gh-host=http://127.0.0.1:{srv.server_address[1]}"]
        env.setdefault("GITHUB_PERSONAL_ACCESS_TOKEN", "ghp_fake_driver_token")
    elif not env.get("GITHUB_PERSONAL_ACCESS_TOKEN"):
        sys.exit("set GITHUB_PERSONAL_ACCESS_TOKEN or pass --fake")
    cmd += extra

    p = subprocess.Popen(cmd, stdin=subprocess.PIPE, stdout=subprocess.PIPE,
                         stderr=sys.stderr, env=env, text=True, bufsize=1)
    nid = [0]
    def rpc(method, params=None, notify=False):
        msg = {"jsonrpc": "2.0", "method": method}
        if params is not None: msg["params"] = params
        if not notify:
            nid[0] += 1; msg["id"] = nid[0]
        p.stdin.write(json.dumps(msg) + "\n"); p.stdin.flush()
        if notify: return None
        while True:
            line = p.stdout.readline()
            if not line:
                sys.exit(f"server exited (code {p.wait()}) before answering {method}")
            resp = json.loads(line)
            if resp.get("id") == msg["id"]:
                if "error" in resp:
                    sys.exit(f"{method} error: {json.dumps(resp['error'])}")
                return resp["result"]

    init = rpc("initialize", {"protocolVersion": "2025-06-18", "capabilities": {},
                              "clientInfo": {"name": "run-skill-driver", "version": "1"}})
    print(f"# server: {init['serverInfo'].get('name')} {init['serverInfo'].get('version')}")
    rpc("notifications/initialized", notify=True)

    rc = 0
    for s in steps:
        if s == "list":
            tools = rpc("tools/list")["tools"]
            print(f"# tools/list: {len(tools)} tools")
            for t in tools: print(t["name"])
        elif s.startswith("call:"):
            _, name, *rest = s.split(":", 2)
            args = json.loads(rest[0]) if rest else {}
            res = rpc("tools/call", {"name": name, "arguments": args})
            print(f"# tools/call {name} isError={res.get('isError', False)}")
            print(json.dumps(res, indent=2))
            rc |= 1 if res.get("isError") else 0
        else:
            sys.exit(f"unknown step {s!r}")
    p.stdin.close(); p.wait(timeout=10)
    return rc

if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
