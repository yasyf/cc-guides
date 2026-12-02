package guide_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/yasyf/cc-guides/guide"
)

func TestValidateCursorPluginValid(t *testing.T) {
	cases := []struct {
		name string
		body string
	}{
		{
			name: "minimal",
			body: `{"name": "my-plugin"}`,
		},
		{
			name: "dotted name",
			body: `{"name": "prompts.chat"}`,
		},
		{
			name: "slop-cop reference manifest",
			body: `{
  "name": "slop-cop",
  "displayName": "Slop Cop",
  "version": "0.1.75",
  "description": "Detect and fix LLM-generated prose tells and plain-language clarity problems via the slop-cop CLI.",
  "author": {
    "name": "Yasyf Mohamedali"
  },
  "homepage": "https://github.com/yasyf/slop-cop",
  "repository": "https://github.com/yasyf/slop-cop",
  "license": "MIT",
  "keywords": ["prose", "writing", "llm", "editing", "cli"],
  "skills": "./skills/",
  "commands": "./commands/"
}`,
		},
		{
			name: "full dual-plugin with hooks, mcpServers, logo, variables",
			body: `{
  "name": "cc-context",
  "version": "0.96.40",
  "description": "Compact codebase-context tools",
  "author": {
    "name": "Yasyf Mohamedali",
    "email": "dev@example.com"
  },
  "homepage": "https://github.com/yasyf/cc-context",
  "repository": "https://github.com/yasyf/cc-context",
  "license": "PolyForm-Noncommercial-1.0.0",
  "logo": "assets/logo.svg",
  "rules": ["./rules/a.mdc", "./rules/b.mdc"],
  "skills": "./plugin/skills/",
  "agents": "./plugin/agents/",
  "commands": "./plugin/commands/",
  "hooks": "./hooks/cursor-hooks.json",
  "mcpServers": "./mcp.cursor.json",
  "variables": {
    "type": "object",
    "properties": {
      "API_TOKEN": {
        "type": "string",
        "title": "API token"
      }
    },
    "required": ["API_TOKEN"]
  }
}`,
		},
		{
			name: "https logo and inline hooks and mcpServers",
			body: `{
  "name": "inline-example",
  "logo": "https://example.com/logo.svg",
  "hooks": {
    "hooks": {
      "sessionStart": [
        {
          "type": "command",
          "command": "CAPT_HOOK_PROVIDER=cursor \"${CURSOR_PLUGIN_ROOT}/bin/tool\" --version"
        }
      ]
    }
  },
  "mcpServers": [
    "./mcp.cursor.json",
    {
      "helper": {
        "type": "stdio",
        "command": "${CURSOR_PLUGIN_ROOT}/bin/helper",
        "args": ["mcp"]
      }
    }
  ]
}`,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if err := guide.ValidateCursorPlugin([]byte(tc.body)); err != nil {
				t.Fatalf("ValidateCursorPlugin(%s) unexpected error: %v", tc.name, err)
			}
		})
	}
}

func TestValidateCursorPluginErrors(t *testing.T) {
	cases := []struct {
		name string
		body string
		want string
	}{
		{"missing name", `{"version": "1.0.0"}`, `requires a "name"`},
		{"uppercase name", `{"name": "BadPlugin"}`, "kebab-case"},
		{"leading hyphen", `{"name": "-bad"}`, "kebab-case"},
		{"trailing dot", `{"name": "bad."}`, "kebab-case"},
		{"spaces in name", `{"name": "bad plugin"}`, "kebab-case"},
		{"claude dependencies", `{"name": "ok", "dependencies": [{"name": "captain-hook"}]}`, `Claude-only field "dependencies"`},
		{"claude channels", `{"name": "ok", "channels": [{"server": "channel"}]}`, `Claude-only field "channels"`},
		{"claude headersHelper", `{"name": "ok", "headersHelper": "sh helper.sh"}`, `Claude-only field "headersHelper"`},
		{"absolute skills path", `{"name": "ok", "skills": "/etc/skills"}`, "must be relative"},
		{"parent traversal path", `{"name": "ok", "commands": "../commands/"}`, `must not contain ".."`},
		{"backslash path", `{"name": "ok", "rules": "rules\\a.mdc"}`, "forward slashes"},
		{"absolute hooks path", `{"name": "ok", "hooks": "/hooks.json"}`, "must be relative"},
		{"traversal logo path", `{"name": "ok", "logo": "../logo.svg"}`, `must not contain ".."`},
		{"author missing name", `{"name": "ok", "author": {"email": "a@b.com"}}`, "author.name"},
		{"non-string keywords", `{"name": "ok", "keywords": ["ok", 42]}`, "keywords[1]"},
		{"inline prompt hook rejected in plugin", `{"name": "ok", "hooks": {"hooks": {"preToolUse": [{"type": "prompt", "prompt": "check"}]}}}`, "command only"},
		{"inline mcp headersHelper rejected", `{"name": "ok", "mcpServers": {"s": {"url": "https://x.test", "headersHelper": "sh a.sh"}}}`, "headersHelper"},
		{"inline mcp channels rejected", `{"name": "ok", "mcpServers": {"channels": [], "mcpServers": {}}}`, "channels"},
		{"invalid variables schema", `{"name": "ok", "variables": {"type": "array"}}`, `variables.type`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := guide.ValidateCursorPlugin([]byte(tc.body))
			if !errors.Is(err, guide.ErrCursorSchema) {
				t.Fatalf("err = %v, want ErrCursorSchema", err)
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err = %q, want substring %q", err, tc.want)
			}
		})
	}
}

func TestValidateCursorHooksValid(t *testing.T) {
	cases := []struct {
		name       string
		pluginOnly bool
		body       string
	}{
		{
			name:       "empty hooks version 1",
			pluginOnly: true,
			body:       `{"version": 1, "hooks": {}}`,
		},
		{
			name:       "plugin command hooks with matcher, timeout, failClosed, loop_limit null",
			pluginOnly: true,
			body: `{
  "version": 1,
  "hooks": {
    "preToolUse": [
      {
        "type": "command",
        "command": "CAPT_HOOK_PROVIDER=cursor \"${CURSOR_PLUGIN_ROOT}/bin/hook\" run preToolUse",
        "matcher": "Shell",
        "timeout": 10,
        "failClosed": true
      }
    ],
    "stop": [
      {
        "type": "command",
        "command": "CAPT_HOOK_PROVIDER=cursor \"${CURSOR_PLUGIN_ROOT}/bin/hook\" run stop",
        "loop_limit": null
      }
    ],
    "subagentStop": [
      {
        "command": "CAPT_HOOK_PROVIDER=cursor \"${CURSOR_PLUGIN_ROOT}/bin/hook\" run subagentStop",
        "loop_limit": 5
      }
    ]
  }
}`,
		},
		{
			name:       "project hooks allow prompt type",
			pluginOnly: false,
			body: `{
  "version": 1,
  "hooks": {
    "beforeShellExecution": [
      {
        "type": "prompt",
        "prompt": "Check command safety: $ARGUMENTS",
        "model": "fast"
      }
    ]
  }
}`,
		},
		{
			name:       "all 21 documented camelCase events",
			pluginOnly: false,
			body: `{
  "version": 1,
  "hooks": {
    "sessionStart": [{"command": "true"}],
    "sessionEnd": [{"command": "true"}],
    "preToolUse": [{"command": "true"}],
    "postToolUse": [{"command": "true"}],
    "postToolUseFailure": [{"command": "true"}],
    "subagentStart": [{"command": "true"}],
    "subagentStop": [{"command": "true"}],
    "beforeShellExecution": [{"command": "true"}],
    "afterShellExecution": [{"command": "true"}],
    "beforeMCPExecution": [{"command": "true"}],
    "afterMCPExecution": [{"command": "true"}],
    "beforeReadFile": [{"command": "true"}],
    "afterFileEdit": [{"command": "true"}],
    "beforeSubmitPrompt": [{"command": "true"}],
    "preCompact": [{"command": "true"}],
    "stop": [{"command": "true"}],
    "afterAgentResponse": [{"command": "true"}],
    "afterAgentThought": [{"command": "true"}],
    "beforeTabFileRead": [{"command": "true"}],
    "afterTabFileEdit": [{"command": "true"}],
    "workspaceOpen": [{"command": "true"}]
  }
}`,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var err error
			if tc.pluginOnly {
				err = guide.ValidateCursorPluginHooks([]byte(tc.body))
			} else {
				err = guide.ValidateCursorHooks([]byte(tc.body))
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
		})
	}
}

func TestValidateCursorHooksErrors(t *testing.T) {
	cases := []struct {
		name       string
		pluginOnly bool
		body       string
		want       string
	}{
		{"missing version", false, `{"hooks": {}}`, `"version": 1`},
		{"wrong version", false, `{"version": 2, "hooks": {}}`, "integer 1"},
		{"string version", false, `{"version": "1", "hooks": {}}`, "integer 1"},
		{"missing hooks", false, `{"version": 1}`, `require a "hooks" object`},
		{"pascalcase PreToolUse", false, `{"version": 1, "hooks": {"PreToolUse": [{"command": "true"}]}}`, `unsupported Cursor hook event "PreToolUse"`},
		{"claude PermissionRequest", false, `{"version": 1, "hooks": {"PermissionRequest": [{"command": "true"}]}}`, `unsupported Cursor hook event "PermissionRequest"`},
		{"claude Notification", false, `{"version": 1, "hooks": {"Notification": [{"command": "true"}]}}`, `unsupported Cursor hook event "Notification"`},
		{"claude nested hooks entry", false, `{"version": 1, "hooks": {"preToolUse": [{"matcher": "Shell", "hooks": [{"type": "command", "command": "true"}]}]}}`, "Claude-style nested"},
		{"entry env field rejected", false, `{"version": 1, "hooks": {"preToolUse": [{"command": "hook", "env": {"CAPT_HOOK_PROVIDER": "cursor"}}]}}`, `must not declare "env"`},
		{"prompt rejected in plugin hooks", true, `{"version": 1, "hooks": {"preToolUse": [{"type": "prompt", "prompt": "check"}]}}`, "command only"},
		{"empty command", false, `{"version": 1, "hooks": {"preToolUse": [{"type": "command", "command": "   "}]}}`, `non-empty "command"`},
		{"CLAUDE_PLUGIN_ROOT var", false, `{"version": 1, "hooks": {"preToolUse": [{"command": "${CLAUDE_PLUGIN_ROOT}/bin/hook"}]}}`, "${CLAUDE_PLUGIN_ROOT}"},
		{"PLUGIN_ROOT var", false, `{"version": 1, "hooks": {"preToolUse": [{"command": "${PLUGIN_ROOT}/bin/hook"}]}}`, "${PLUGIN_ROOT}"},
		{"zero timeout", false, `{"version": 1, "hooks": {"preToolUse": [{"command": "true", "timeout": 0}]}}`, "positive number"},
		{"negative loop_limit", false, `{"version": 1, "hooks": {"stop": [{"command": "true", "loop_limit": -1}]}}`, "non-negative integer"},
		{"non-bool failClosed", false, `{"version": 1, "hooks": {"preToolUse": [{"command": "true", "failClosed": "yes"}]}}`, "boolean"},
		{"non-string matcher", false, `{"version": 1, "hooks": {"preToolUse": [{"command": "true", "matcher": 123}]}}`, "matcher must be a string"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var err error
			if tc.pluginOnly {
				err = guide.ValidateCursorPluginHooks([]byte(tc.body))
			} else {
				err = guide.ValidateCursorHooks([]byte(tc.body))
			}
			if !errors.Is(err, guide.ErrCursorSchema) {
				t.Fatalf("err = %v, want ErrCursorSchema", err)
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err = %q, want substring %q", err, tc.want)
			}
		})
	}
}

func TestValidateCursorMCPValid(t *testing.T) {
	cases := []struct {
		name string
		body string
	}{
		{
			name: "empty mcpServers",
			body: `{"mcpServers": {}}`,
		},
		{
			name: "plugin stdio server with CURSOR_PLUGIN_ROOT and workspaceFolder",
			body: `{
  "mcpServers": {
    "cc-notes": {
      "type": "stdio",
      "command": "${CURSOR_PLUGIN_ROOT}/bin/cc-notes",
      "args": ["mcp", "--dir", "${workspaceFolder}"],
      "env": {
        "LOG_LEVEL": "${env:LOG_LEVEL}"
      },
      "cwd": "${CURSOR_PLUGIN_ROOT}"
    }
  }
}`,
		},
		{
			name: "remote HTTP server with headers and OAuth auth",
			body: `{
  "mcpServers": {
    "remote-api": {
      "url": "https://api.example.com/mcp",
      "headers": {
        "Authorization": "Bearer ${env:API_TOKEN}"
      },
      "auth": {
        "CLIENT_ID": "${env:MCP_CLIENT_ID}",
        "CLIENT_SECRET": "${env:MCP_CLIENT_SECRET}",
        "scopes": ["read", "write"]
      }
    }
  }
}`,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if err := guide.ValidateCursorMCP([]byte(tc.body)); err != nil {
				t.Fatalf("ValidateCursorMCP(%s) unexpected error: %v", tc.name, err)
			}
		})
	}
}

func TestValidateCursorMCPErrors(t *testing.T) {
	cases := []struct {
		name string
		body string
		want string
	}{
		{"top-level channels", `{"channels": [{"server": "channel"}], "mcpServers": {}}`, `Claude-only "channels"`},
		{"missing mcpServers", `{}`, `requires an "mcpServers"`},
		{"server headersHelper", `{"mcpServers": {"cc-slack": {"url": "http://127.0.0.1:7378/mcp", "headersHelper": "sh scripts/tools-headers.sh"}}}`, `Claude-only field "headersHelper"`},
		{"server channels", `{"mcpServers": {"cc-present": {"command": "cc-present", "channels": []}}}`, `Claude-only field "channels"`},
		{"neither command nor url", `{"mcpServers": {"broken": {"args": ["mcp"]}}}`, `either "command"`},
		{"both command and url", `{"mcpServers": {"broken": {"command": "x", "url": "https://x.test"}}}`, `must not declare both`},
		{"PLUGIN_ROOT unexpanded", `{"mcpServers": {"s": {"command": "${PLUGIN_ROOT}/bin/s"}}}`, "${PLUGIN_ROOT}"},
		{"PLUGIN_DATA unexpanded", `{"mcpServers": {"s": {"command": "s", "env": {"DATA": "${PLUGIN_DATA}"}}}}`, "${PLUGIN_DATA}"},
		{"CLAUDE_PLUGIN_ROOT in cursor mcp", `{"mcpServers": {"s": {"command": "${CLAUDE_PLUGIN_ROOT}/bin/s"}}}`, "${CLAUDE_PLUGIN_ROOT}"},
		{"bad stdio type", `{"mcpServers": {"s": {"type": "http", "command": "s"}}}`, `type must be "stdio"`},
		{"envFile on remote server", `{"mcpServers": {"s": {"url": "https://x.test/mcp", "envFile": ".env"}}}`, "only supported on stdio"},
		{"auth missing CLIENT_ID", `{"mcpServers": {"s": {"url": "https://x.test/mcp", "auth": {"scopes": ["read"]}}}}`, "CLIENT_ID"},
		{"non-string arg", `{"mcpServers": {"s": {"command": "s", "args": [1]}}}`, "args[0]"},
		{"non-string env value", `{"mcpServers": {"s": {"command": "s", "env": {"K": 1}}}}`, "env.K"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := guide.ValidateCursorMCP([]byte(tc.body))
			if !errors.Is(err, guide.ErrCursorSchema) {
				t.Fatalf("err = %v, want ErrCursorSchema", err)
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err = %q, want substring %q", err, tc.want)
			}
		})
	}
}

// ValidateCursorArtifact dispatches only on Cursor artifact target paths; Claude
// Code artifacts carrying CC-only fields (dependencies, channels, headersHelper,
// PascalCase nested hooks, ${CLAUDE_PLUGIN_ROOT}) must pass untouched.
func TestValidateCursorArtifactLeavesClaudeArtifactsUntouched(t *testing.T) {
	claudePlugin := []byte(`{
  "name": "cc-slack",
  "version": "0.20.232",
  "channels": [{"server": "channel", "displayName": "cc-slack"}],
  "dependencies": [{"name": "captain-hook", "marketplace": "captain-hook", "version": ">=12.104.0"}],
  "mcpServers": {
    "cc-slack": {
      "type": "http",
      "url": "http://127.0.0.1:7378/mcp",
      "headersHelper": "sh \"$CLAUDE_PLUGIN_ROOT/scripts/tools-headers.sh\""
    }
  }
}`)
	claudeHooks := []byte(`{
  "hooks": {
    "PreToolUse": [
      {"hooks": [{"type": "command", "command": "\"${CLAUDE_PLUGIN_ROOT}/bin/hook\" run PreToolUse"}]}
    ],
    "PermissionRequest": [
      {"hooks": [{"type": "command", "command": "\"${CLAUDE_PLUGIN_ROOT}/bin/hook\" run PermissionRequest"}]}
    ]
  }
}`)
	claudeMCP := []byte(`{
  "mcpServers": {
    "cc-slack": {
      "type": "http",
      "url": "http://127.0.0.1:7378/mcp",
      "headersHelper": "sh \"$CLAUDE_PLUGIN_ROOT/scripts/tools-headers.sh\""
    }
  }
}`)

	for _, tc := range []struct {
		target string
		body   []byte
	}{
		{".claude-plugin/plugin.json", claudePlugin},
		{"plugin/.claude-plugin/plugin.json", claudePlugin},
		{"hooks/hooks.json", claudeHooks},
		{"plugin/hooks/hooks.json", claudeHooks},
		{".mcp.json", claudeMCP},
		{"plugin/.mcp.json", claudeMCP},
		{".claude/settings.json", []byte(`{"enabledPlugins": {"x@y": true}}`)},
	} {
		if err := guide.ValidateCursorArtifact(tc.target, tc.body); err != nil {
			t.Errorf("ValidateCursorArtifact(%q) must ignore Claude artifact, got: %v", tc.target, err)
		}
	}

	// Cursor targets ARE validated and reject the same CC payloads.
	for _, tc := range []struct {
		target string
		body   []byte
	}{
		{".cursor-plugin/plugin.json", claudePlugin},
		{"plugins/foo/.cursor-plugin/plugin.json", claudePlugin},
		{"hooks/cursor-hooks.json", claudeHooks},
		{"cursor-hooks.json", claudeHooks},
		{".cursor/hooks.json", claudeHooks},
		{"mcp.cursor.json", claudeMCP},
		{"plugin/mcp.cursor.json", claudeMCP},
		{".cursor/mcp.json", claudeMCP},
	} {
		if err := guide.ValidateCursorArtifact(tc.target, tc.body); !errors.Is(err, guide.ErrCursorSchema) {
			t.Errorf("ValidateCursorArtifact(%q) err = %v, want ErrCursorSchema", tc.target, err)
		}
	}
}
