package cli_test

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yasyf/cc-guides/guide"
	"github.com/yasyf/cc-guides/source"
)

const ccGuidesSource = "\n[sources.cc-guides]\nsource = \"github:yasyf/cc-guides@main\"\n"

// repoPackRoot returns the cc-guides repository root, verifying that its pack
// manifest (.claude/cc-guides.toml) loads cleanly.
func repoPackRoot(t *testing.T) string {
	t.Helper()
	abs, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	man, err := source.LoadManifestFrom(abs)
	if err != nil {
		t.Fatalf("LoadManifestFrom(%q): %v", abs, err)
	}
	if man.Name != "cc-guides" || man.Guides != "guides" {
		t.Fatalf("manifest = %+v, want name=cc-guides guides=guides", man)
	}
	return abs
}

// The shipped guides/ pack must pass `cc-guides lint` with zero violations.
func TestShippedGuidesPackLintsClean(t *testing.T) {
	root := repoPackRoot(t)
	guidesDir := filepath.Join(root, "guides")
	if code, _, errout := exec("lint", guidesDir); code != 0 {
		t.Fatalf("cc-guides lint %s failed (exit %d):\n%s", guidesDir, code, errout)
	}
}

// Adding Cursor dual-plugin fragments beside an existing Claude Code plugin layout
// must leave every .claude-plugin/, hooks/hooks.json, and .mcp.json artifact
// byte-identical while producing schema-valid Cursor manifests.
func TestDualPluginClaudeByteIdenticalParityAndCursorValidity(t *testing.T) {
	packRoot := repoPackRoot(t)
	repo(t)

	// 1. Existing Claude Code plugin layouts (plugin.json with dependencies + channels,
	//    CC nested PascalCase hooks/hooks.json, and .mcp.json with headersHelper).
	write(t, ".claude/fragments/claude-plugin/layout.toml",
		"target = \".claude-plugin/plugin.json\"\n\nfragments = [\"base\"]\n")
	write(t, ".claude/fragments/claude-plugin/base.fragment.json", `{
  "name": "cc-slack",
  "version": "0.20.232",
  "description": "Shared Slack agent plugin.",
  "author": {
    "name": "Yasyf Mohamedali",
    "url": "https://github.com/yasyf"
  },
  "channels": [
    {
      "server": "channel",
      "displayName": "cc-slack"
    }
  ],
  "dependencies": [
    {
      "name": "captain-hook",
      "marketplace": "captain-hook",
      "version": ">=12.104.0"
    }
  ]
}
`)

	write(t, ".claude/fragments/hooks/hooks.json/layout.toml",
		"fragments = [\"base\"]\n")
	write(t, ".claude/fragments/hooks/hooks.json/base.fragment.json", `{
  "hooks": {
    "PreToolUse": [
      {
        "hooks": [
          {
            "type": "command",
            "command": "\"${CLAUDE_PLUGIN_ROOT}/bin/hook\" run PreToolUse"
          }
        ]
      }
    ],
    "PermissionRequest": [
      {
        "hooks": [
          {
            "type": "command",
            "command": "\"${CLAUDE_PLUGIN_ROOT}/bin/hook\" run PermissionRequest"
          }
        ]
      }
    ]
  }
}
`)

	write(t, ".claude/fragments/mcp-json/layout.toml",
		"target = \".mcp.json\"\n\nfragments = [\"base\"]\n")
	write(t, ".claude/fragments/mcp-json/base.fragment.json", `{
  "mcpServers": {
    "cc-slack": {
      "type": "http",
      "url": "http://127.0.0.1:7378/mcp",
      "headersHelper": "sh \"$CLAUDE_PLUGIN_ROOT/scripts/tools-headers.sh\""
    }
  }
}
`)

	if code, _, errout := exec("render"); code != 0 {
		t.Fatalf("baseline CC render failed (exit %d): %s", code, errout)
	}

	ccPaths := []string{".claude-plugin/plugin.json", "hooks/hooks.json", ".mcp.json"}
	ccSnapshots := map[string][]byte{}
	for _, p := range ccPaths {
		data, err := os.ReadFile(p) // #nosec G304 -- reads fixed test artifact paths under t.TempDir()
		if err != nil {
			t.Fatalf("reading baseline %s: %v", p, err)
		}
		ccSnapshots[p] = data
	}

	// 2. Add Cursor dual-plugin layouts consuming the shipped cc-guides pack.
	write(t, ".claude/fragments/cursor-plugin/layout.toml", `target = ".cursor-plugin/plugin.json"

fragments = [
  { use = "cc-guides:cursor-plugin-base", args = { name = "cc-slack", repo = "yasyf/cc-slack", license = "PolyForm-Noncommercial-1.0.0" } },
  "cc-guides:cursor-plugin-hooks",
  "cc-guides:cursor-plugin-mcp",
  "overrides",
]
`+ccGuidesSource)
	write(t, ".claude/fragments/cursor-plugin/overrides.fragment.json", `{
  "version": "0.20.232",
  "description": "Shared Slack agent plugin.",
  "author": {
    "name": "Yasyf Mohamedali"
  },
  "skills": "./skills/"
}
`)

	write(t, ".claude/fragments/hooks/cursor-hooks.json/layout.toml", `fragments = [
  { use = "cc-guides:cursor-hooks-capt-hook", args = { binary = "hook" } },
]
`+ccGuidesSource)

	write(t, ".claude/fragments/mcp.cursor.json/layout.toml", `fragments = [
  { use = "cc-guides:mcp-cursor-stdio", args = { server = "cc-slack", binary = "cc-slack", subcommand = "mcp-stdio" } },
]
`+ccGuidesSource)

	sourceArg := "cc-guides=" + packRoot
	if code, _, errout := exec("render", "--source", sourceArg); code != 0 {
		t.Fatalf("dual-plugin render failed (exit %d): %s", code, errout)
	}

	// 3. Assert 100% byte-identical Claude Code outputs.
	for _, p := range ccPaths {
		got, err := os.ReadFile(p) // #nosec G304 -- reads fixed test artifact paths under t.TempDir()
		if err != nil {
			t.Fatalf("reading post-dual %s: %v", p, err)
		}
		if !bytes.Equal(got, ccSnapshots[p]) {
			t.Fatalf("%s changed after adding Cursor layouts:\ngot:\n%s\nwant:\n%s", p, got, ccSnapshots[p])
		}
	}

	// 4. Assert every Cursor artifact is schema-valid and matches exact expectations.
	cursorPlugin, err := os.ReadFile(".cursor-plugin/plugin.json")
	if err != nil {
		t.Fatal(err)
	}
	wantCursorPlugin := `{
  "name": "cc-slack",
  "homepage": "https://github.com/yasyf/cc-slack",
  "repository": "https://github.com/yasyf/cc-slack",
  "license": "PolyForm-Noncommercial-1.0.0",
  "hooks": "./hooks/cursor-hooks.json",
  "mcpServers": "./mcp.cursor.json",
  "version": "0.20.232",
  "description": "Shared Slack agent plugin.",
  "author": {
    "name": "Yasyf Mohamedali"
  },
  "skills": "./skills/"
}
`
	if string(cursorPlugin) != wantCursorPlugin {
		t.Fatalf(".cursor-plugin/plugin.json:\n%s\nwant:\n%s", cursorPlugin, wantCursorPlugin)
	}
	if err := guide.ValidateCursorPlugin(cursorPlugin); err != nil {
		t.Fatalf("ValidateCursorPlugin: %v", err)
	}

	cursorHooks, err := os.ReadFile("hooks/cursor-hooks.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := guide.ValidateCursorPluginHooks(cursorHooks); err != nil {
		t.Fatalf("ValidateCursorPluginHooks: %v", err)
	}
	assertCaptHookCursorHooks(t, cursorHooks, `CAPT_HOOK_PROVIDER=cursor "${CURSOR_PLUGIN_ROOT}/bin/hook" run `)

	cursorMCP, err := os.ReadFile("mcp.cursor.json")
	if err != nil {
		t.Fatal(err)
	}
	wantCursorMCP := `{
  "mcpServers": {
    "cc-slack": {
      "type": "stdio",
      "command": "${CURSOR_PLUGIN_ROOT}/bin/cc-slack",
      "args": [
        "mcp-stdio"
      ]
    }
  }
}
`
	if string(cursorMCP) != wantCursorMCP {
		t.Fatalf("mcp.cursor.json:\n%s\nwant:\n%s", cursorMCP, wantCursorMCP)
	}
	if err := guide.ValidateCursorMCP(cursorMCP); err != nil {
		t.Fatalf("ValidateCursorMCP: %v", err)
	}

	// 5. `cc-guides check` must report OK for all 6 artifacts.
	code, out, errout := exec("check", "--source", sourceArg)
	if code != 0 {
		t.Fatalf("check failed (exit %d): %s", code, errout)
	}
	for _, want := range []string{
		"OK\t.claude-plugin/plugin.json\n",
		"OK\t.cursor-plugin/plugin.json\n",
		"OK\t.mcp.json\n",
		"OK\thooks/cursor-hooks.json\n",
		"OK\thooks/hooks.json\n",
		"OK\tmcp.cursor.json\n",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("check output missing %q:\n%s", want, out)
		}
	}
}

// Verify all remaining shipped Cursor fragments compose cleanly with overlays:
// - mcp-cursor-stdio + local overlay extending args with ${workspaceFolder} (cc-notes pattern)
// - mcp-cursor-command (cc-context scripts/mcp.sh pattern)
// - mcp-cursor-base + remote HTTP server
// - cursor-hooks-capt-hook-repo (.cursor/hooks.json pattern)
// - cursor-hooks-base + custom sessionStart pre-warm hook (slop-cop pattern)
func TestShippedCursorFragmentsAllVariants(t *testing.T) {
	packRoot := repoPackRoot(t)
	repo(t)

	// cc-notes stdio MCP with extra --dir ${workspaceFolder} args merged via array union.
	write(t, ".claude/fragments/mcp.cursor.json/layout.toml", `fragments = [
  { use = "cc-guides:mcp-cursor-stdio", args = { server = "cc-notes", binary = "cc-notes", subcommand = "mcp" } },
  "extra-args",
]
`+ccGuidesSource)
	write(t, ".claude/fragments/mcp.cursor.json/extra-args.fragment.json", `{
  "mcpServers": {
    "cc-notes": {
      "args": ["--dir", "${workspaceFolder}"],
      "env": {
        "CCN_LOG": "${env:CCN_LOG}"
      }
    }
  }
}
`)

	// cc-context command wrapper MCP.
	write(t, ".claude/fragments/plugin/mcp.cursor.json/layout.toml", `fragments = [
  { use = "cc-guides:mcp-cursor-command", args = { server = "cc-context", command = "scripts/mcp.sh" } },
]
`+ccGuidesSource)

	// Repo-level .cursor/mcp.json starting from mcp-cursor-base.
	write(t, ".claude/fragments/cursor-mcp/layout.toml", `target = ".cursor/mcp.json"

fragments = [
  "cc-guides:mcp-cursor-base",
  "servers",
]
`+ccGuidesSource)
	write(t, ".claude/fragments/cursor-mcp/servers.fragment.json", `{
  "mcpServers": {
    "remote": {
      "url": "https://mcp.example.com/mcp",
      "headers": {
        "Authorization": "Bearer ${env:MCP_TOKEN}"
      }
    }
  }
}
`)

	// Repo-level .cursor/hooks.json dispatching capt-hook.
	write(t, ".claude/fragments/cursor-repo-hooks/layout.toml", `target = ".cursor/hooks.json"

fragments = [
  { use = "cc-guides:cursor-hooks-capt-hook-repo", args = { command = "capt-hook" } },
]
`+ccGuidesSource)

	// Minimal custom plugin hooks using cursor-hooks-base (slop-cop pre-warm pattern).
	write(t, ".claude/fragments/hooks/cursor-hooks.json/layout.toml", `fragments = [
  "cc-guides:cursor-hooks-base",
  "prewarm",
]
`+ccGuidesSource)
	write(t, ".claude/fragments/hooks/cursor-hooks.json/prewarm.fragment.json", `{
  "hooks": {
    "sessionStart": [
      {
        "type": "command",
        "command": "CAPT_HOOK_PROVIDER=cursor \"${CURSOR_PLUGIN_ROOT}/bin/slop-cop\" --version >/dev/null 2>&1 || true"
      }
    ]
  }
}
`)

	sourceArg := "cc-guides=" + packRoot
	if code, _, errout := exec("render", "--source", sourceArg); code != 0 {
		t.Fatalf("render failed (exit %d): %s", code, errout)
	}

	notesMCP, err := os.ReadFile("mcp.cursor.json")
	if err != nil {
		t.Fatal(err)
	}
	wantNotesMCP := `{
  "mcpServers": {
    "cc-notes": {
      "type": "stdio",
      "command": "${CURSOR_PLUGIN_ROOT}/bin/cc-notes",
      "args": [
        "mcp",
        "--dir",
        "${workspaceFolder}"
      ],
      "env": {
        "CCN_LOG": "${env:CCN_LOG}"
      }
    }
  }
}
`
	if string(notesMCP) != wantNotesMCP {
		t.Fatalf("mcp.cursor.json:\n%s\nwant:\n%s", notesMCP, wantNotesMCP)
	}

	ctxMCP, err := os.ReadFile("plugin/mcp.cursor.json")
	if err != nil {
		t.Fatal(err)
	}
	wantCtxMCP := `{
  "mcpServers": {
    "cc-context": {
      "type": "stdio",
      "command": "${CURSOR_PLUGIN_ROOT}/scripts/mcp.sh"
    }
  }
}
`
	if string(ctxMCP) != wantCtxMCP {
		t.Fatalf("plugin/mcp.cursor.json:\n%s\nwant:\n%s", ctxMCP, wantCtxMCP)
	}

	repoHooks, err := os.ReadFile(".cursor/hooks.json")
	if err != nil {
		t.Fatal(err)
	}
	assertCaptHookCursorHooks(t, repoHooks, "CAPT_HOOK_PROVIDER=cursor capt-hook run ")

	if code, _, errout := exec("check", "--source", sourceArg); code != 0 {
		t.Fatalf("check failed (exit %d): %s", code, errout)
	}
}

// Render must refuse invalid Cursor artifacts before writing any file or lock,
// and check must reject a layout that composes an invalid Cursor artifact.
func TestRenderRefusesInvalidCursorSchemaAtomically(t *testing.T) {
	cases := []struct {
		name     string
		dir      string
		target   string
		fragment string
		wantErr  string
	}{
		{
			name:     "plugin with claude dependencies",
			dir:      ".claude/fragments/cursor-plugin",
			target:   ".cursor-plugin/plugin.json",
			fragment: `{"name": "bad", "dependencies": [{"name": "captain-hook"}]}`,
			wantErr:  "dependencies",
		},
		{
			name:     "hooks with pascalcase event",
			dir:      ".claude/fragments/hooks/cursor-hooks.json",
			target:   "hooks/cursor-hooks.json",
			fragment: `{"version": 1, "hooks": {"PreToolUse": [{"command": "hook"}]}}`,
			wantErr:  "PreToolUse",
		},
		{
			name:     "plugin hooks with prompt type",
			dir:      ".claude/fragments/hooks/cursor-hooks.json",
			target:   "hooks/cursor-hooks.json",
			fragment: `{"version": 1, "hooks": {"preToolUse": [{"type": "prompt", "prompt": "check"}]}}`,
			wantErr:  "command only",
		},
		{
			name:     "mcp with headersHelper",
			dir:      ".claude/fragments/mcp.cursor.json",
			target:   "mcp.cursor.json",
			fragment: `{"mcpServers": {"s": {"url": "http://127.0.0.1:7378/mcp", "headersHelper": "sh h.sh"}}}`,
			wantErr:  "headersHelper",
		},
		{
			name:     "mcp with channels",
			dir:      ".claude/fragments/mcp.cursor.json",
			target:   "mcp.cursor.json",
			fragment: `{"channels": [{"server": "ch"}], "mcpServers": {}}`,
			wantErr:  "channels",
		},
		{
			name:     "mcp with CLAUDE_PLUGIN_ROOT",
			dir:      ".claude/fragments/mcp.cursor.json",
			target:   "mcp.cursor.json",
			fragment: `{"mcpServers": {"s": {"command": "${CLAUDE_PLUGIN_ROOT}/bin/s"}}}`,
			wantErr:  "${CLAUDE_PLUGIN_ROOT}",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			repo(t)
			var lay strings.Builder
			if tc.dir != ".claude/fragments/"+tc.target {
				lay.WriteString("target = \"" + tc.target + "\"\n\n")
			}
			lay.WriteString("fragments = [\"bad\"]\n")
			write(t, tc.dir+"/layout.toml", lay.String())
			write(t, tc.dir+"/bad.fragment.json", tc.fragment+"\n")

			code, _, errout := exec("render")
			if code != 2 || !strings.Contains(errout, tc.wantErr) {
				t.Fatalf("render code=%d err=%q, want exit 2 containing %q", code, errout, tc.wantErr)
			}
			if _, err := os.Stat(tc.target); !os.IsNotExist(err) {
				t.Fatalf("refused render must not write %s", tc.target)
			}
			if _, err := os.Stat(".claude/fragments/cc-guides.lock"); !os.IsNotExist(err) {
				t.Fatal("refused render must not write cc-guides.lock")
			}
		})
	}
}

func TestCheckRejectsInvalidCursorSchema(t *testing.T) {
	packRoot := repoPackRoot(t)
	repo(t)
	write(t, ".claude/fragments/mcp.cursor.json/layout.toml", `fragments = [
  { use = "cc-guides:mcp-cursor-stdio", args = { server = "cc-notes", binary = "cc-notes", subcommand = "mcp" } },
  "overrides",
]
`+ccGuidesSource)
	write(t, ".claude/fragments/mcp.cursor.json/overrides.fragment.json", "{}\n")

	sourceArg := "cc-guides=" + packRoot
	if code, _, errout := exec("render", "--source", sourceArg); code != 0 {
		t.Fatalf("baseline render failed (exit %d): %s", code, errout)
	}

	// Introduce a Claude-only headersHelper in the local overlay; check must reject
	// it with exit 2 (matching render) rather than reporting OK or STALE.
	write(t, ".claude/fragments/mcp.cursor.json/overrides.fragment.json", `{
  "mcpServers": {
    "cc-notes": {
      "headersHelper": "sh scripts/tools-headers.sh"
    }
  }
}
`)
	code, _, errout := exec("check", "--source", sourceArg)
	if code != 2 || !strings.Contains(errout, "headersHelper") {
		t.Fatalf("check code=%d err=%q, want exit 2 containing headersHelper", code, errout)
	}
}

func assertCaptHookCursorHooks(t *testing.T, data []byte, cmdPrefix string) {
	t.Helper()
	var doc struct {
		Version int                         `json:"version"`
		Hooks   map[string][]map[string]any `json:"hooks"`
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatalf("json.Unmarshal: %v", err)
	}
	if doc.Version != 1 {
		t.Fatalf("version = %d, want 1", doc.Version)
	}
	expectedEvents := []string{
		"preToolUse",
		"postToolUse",
		"postToolUseFailure",
		"beforeShellExecution",
		"beforeMCPExecution",
		"beforeSubmitPrompt",
		"stop",
		"subagentStart",
		"subagentStop",
		"sessionStart",
		"sessionEnd",
		"preCompact",
	}
	if len(doc.Hooks) != len(expectedEvents) {
		t.Fatalf("event count = %d, want %d", len(doc.Hooks), len(expectedEvents))
	}
	for _, ev := range expectedEvents {
		entries, ok := doc.Hooks[ev]
		if !ok || len(entries) != 1 {
			t.Fatalf("event %q entries = %v, want 1 entry", ev, entries)
		}
		entry := entries[0]
		if entry["type"] != "command" {
			t.Errorf("event %q type = %v, want command", ev, entry["type"])
		}
		wantCmd := cmdPrefix + ev
		if entry["command"] != wantCmd {
			t.Errorf("event %q command = %q, want %q", ev, entry["command"], wantCmd)
		}
		if _, hasNested := entry["hooks"]; hasNested {
			t.Errorf("event %q must not have nested hooks array", ev)
		}
		if _, hasEnv := entry["env"]; hasEnv {
			t.Errorf("event %q must not have env field", ev)
		}
		if ev == "stop" || ev == "subagentStop" {
			val, exists := entry["loop_limit"]
			if !exists || val != nil {
				t.Errorf("event %q loop_limit = %v (exists=%v), want explicit null", ev, val, exists)
			}
		}
	}
}
