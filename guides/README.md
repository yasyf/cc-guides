# guides

Shared Cursor dual-plugin fragments published by `yasyf/cc-guides` (`.claude/cc-guides.toml` sets `guides = "guides"`). Consumers import them via `github:yasyf/cc-guides@main` to render `.cursor-plugin/plugin.json`, `hooks/cursor-hooks.json` (or `.cursor/hooks.json`), and `mcp.cursor.json` beside their existing Claude Code plugin manifests without modifying `.claude-plugin/`.

## Fragments (`json/`)

| Fragment | Target | Args | Purpose |
| --- | --- | --- | --- |
| `cursor-plugin-base` | `.cursor-plugin/plugin.json` | `name`, `repo`, `license` | Base Cursor plugin metadata (`name`, `homepage`, `repository`, `license`). Merge with a local overlay for `version`, `description`, `author`, `keywords`, and any non-default component paths. |
| `cursor-plugin-hooks` | `.cursor-plugin/plugin.json` | none | Opt-in `"hooks": "./hooks/cursor-hooks.json"` mixin. |
| `cursor-plugin-mcp` | `.cursor-plugin/plugin.json` | none | Opt-in `"mcpServers": "./mcp.cursor.json"` mixin. |
| `cursor-hooks-base` | `hooks/cursor-hooks.json` or `.cursor/hooks.json` | none | Minimal `version: 1` empty `hooks` envelope for custom Cursor hook overlays. |
| `cursor-hooks-capt-hook` | `hooks/cursor-hooks.json` | `binary` | Plugin hooks wiring all 12 `captain-hook` camelCase Cursor events via `CAPT_HOOK_PROVIDER=cursor "${CURSOR_PLUGIN_ROOT}/bin/{{binary}}" run <event>` (`loop_limit: null` on `stop`/`subagentStop`). |
| `cursor-hooks-capt-hook-repo` | `.cursor/hooks.json` | `command` | Repo-level hooks wiring the same 12 camelCase Cursor events via `CAPT_HOOK_PROVIDER=cursor {{command}} run <event>`. |
| `mcp-cursor-base` | `mcp.cursor.json` or `.cursor/mcp.json` | none | Minimal empty `mcpServers` envelope for custom MCP overlays. |
| `mcp-cursor-stdio` | `mcp.cursor.json` | `server`, `binary`, `subcommand` | Stdio MCP server running `${CURSOR_PLUGIN_ROOT}/bin/{{binary}}` with `args: ["{{subcommand}}"]`. Overlay extra `args`/`env` via JSON merge. |
| `mcp-cursor-command` | `mcp.cursor.json` | `server`, `command` | Stdio MCP server running `${CURSOR_PLUGIN_ROOT}/{{command}}` (for wrapper scripts or subcommand-less binaries). |

## Cursor Schema Subtleties

- **Discovery override:** Specifying `skills`, `commands`, `agents`, `rules`, `hooks`, or `mcpServers` in `.cursor-plugin/plugin.json` replaces default folder discovery for that component, so optional component pointers stay opt-in.
- **No Claude-only fields:** `.cursor-plugin/plugin.json` omits `dependencies` and `channels`; `mcp.cursor.json` omits `headersHelper` and `channels` and uses `${CURSOR_PLUGIN_ROOT}` (never `${PLUGIN_ROOT}` or `${PLUGIN_DATA}`, which Cursor does not expand).
- **Flat hooks, inline env:** Cursor `hooks.json` uses flat entry objects under camelCase event keys (`version: 1`), has no `env` field (`CAPT_HOOK_PROVIDER=cursor` is passed inline in `command`), and plugin hooks support `command` only (not `prompt`).
- **`stop`/`subagentStop` working directory:** Plugin hooks run from `CURSOR_PLUGIN_ROOT` except `stop` and `subagentStop`, which run from the workspace root, so commands always reference `"${CURSOR_PLUGIN_ROOT}/bin/..."`.
- **Target surfaces:** IDE / Agents Window, Cloud Agents, and `cursor-agent` (`grok` TUI specifics deferred). Hosted Cloud Agents skip `sessionStart`, `sessionEnd`, and `beforeMCPExecution` cleanly while honoring the remaining events.
