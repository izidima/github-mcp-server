---
name: run-github-mcp-server
description: Build, run, start, smoke-test and drive the GitHub MCP Server (stdio) — list tools, call a tool like get_me, verify a tool change end-to-end against a local fake GitHub with no token or network. Use when asked to run the server, try a tool, or confirm a change works beyond unit tests.
---

# Run github-mcp-server

A Go MCP server spoken to over stdio JSON-RPC. The agent path is
`.claude/skills/run-github-mcp-server/driver.py`: it spawns the binary,
does the MCP handshake, then runs `list` / `call:` steps. With `--fake`
it also starts a local fake GitHub and points the server at it, so no
token and no network are needed. Paths below are relative to the repo root.

## Prerequisites

Go per `go.mod` (the toolchain auto-downloads) and `python3` (stdlib only).

## Build

```bash
go build -o github-mcp-server ./cmd/github-mcp-server
```

~30 s cold (module downloads), ~1 s warm. The binary is gitignored.
The UI bundle (`script/build-ui`) is **not** needed for the Go build.

## Run (agent path)

```bash
python3 .claude/skills/run-github-mcp-server/driver.py --fake list call:get_me
```

Prints `# tools/list: 46 tools`, the tool names, then the `get_me` result
(`"login":"octo-fake"`). Server logs and `fake-github: GET /api/v3/...`
request lines go to stderr — that is how you see which GitHub endpoints a
tool hits.

Steps and flags:

- `list` — tools/list.
- `call:<tool>:<json-args>` — tools/call, e.g.
  `'call:get_file_contents:{"owner":"o","repo":"r","path":"README.md"}'`.
  Exit code is 1 if any call returns `isError`.
- Server flags go after `--`:

```bash
python3 .claude/skills/run-github-mcp-server/driver.py --fake list -- --toolsets=context,repos --read-only
```

  (→ 17 tools.)
- `--bin PATH` to use another binary.
- Without `--fake` the driver talks to real api.github.com and requires
  `GITHUB_PERSONAL_ACCESS_TOKEN` (not verified in this container).

To test a tool that needs other endpoints, add a route to the `Fake`
class in `driver.py`; unrouted paths return 404 with
`fake-github has no route` in the tool's error text.

## Direct invocation / tests

Most PRs touch `pkg/github/*` tool handlers, which have unit tests with
mocked HTTP — usually the fastest check:

```bash
go test ./pkg/github -run 'Test_GetMe$'
```

(Test names use `Test_<Tool>`; `-run TestGetMe`, as `.github/copilot-instructions.md`
suggests, matches nothing and passes silently with `[no tests to run]`.)

```bash
script/test
```

(`go test -race ./...`, ~2–3 min cold.) If you change a tool's schema, run
`UPDATE_TOOLSNAPS=true go test ./...` and `script/generate-docs`.

## Run (human path)

`GITHUB_PERSONAL_ACCESS_TOKEN=... ./github-mcp-server stdio` then wire it
into an MCP client. It just waits on stdin — useless headless; use the driver.

## Gotchas

- **No token → refuses to start**: `authentication required: set
  GITHUB_PERSONAL_ACCESS_TOKEN, ...`. Even `tools/list` needs one; any
  dummy value works when the server never reaches GitHub (`--fake` sets
  `ghp_fake_driver_token`).
- **`--gh-host http://127.0.0.1:PORT`** is treated as GHES: REST goes to
  `/api/v3/`, GraphQL to `/api/graphql`. That is what makes the fake work;
  the port is preserved.
- **Startup scope probe**: the server sends `HEAD /api/v3/` and reads
  `X-OAuth-Scopes` to filter tools. If that fails it logs
  `failed to fetch token scopes, continuing without scope filtering` and
  serves every tool — so a fake without HEAD silently changes the tool list.
- **Fixed-ref lookups**: `get_file_contents` without `ref` first fetches the
  repo, then `git/ref/heads/<default_branch>`; a fake needs both routes.
- The preinstalled `golangci-lint` is built with Go 1.25 and refuses this
  Go 1.27 module (`script/lint` fails). Use `gofmt -l` and `go vet` locally;
  CI runs the real linter.

## Troubleshooting

| Symptom | Fix |
|---|---|
| `set GITHUB_PERSONAL_ACCESS_TOKEN or pass --fake` | Driver run without either; add `--fake` or export a token. |
| `ok ... [no tests to run]` | Wrong `-run` pattern; tool tests are named `Test_<Tool>`. |
| WARN `unexpected status code: 501` on scopes | Fake has no `do_HEAD`; keep the one in `driver.py`. |
| `can't load config: the Go language version (go1.25) used to build golangci-lint is lower than ...` | Old system golangci-lint; see Gotchas. |
