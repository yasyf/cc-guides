package guide

import (
	"encoding/json"
	"fmt"
	"path"
	"regexp"
	"strconv"
	"strings"
)

var cursorPluginNameRe = regexp.MustCompile(`^[a-z0-9]([a-z0-9.-]*[a-z0-9])?$`)

// cursorHookEvents is the documented set of camelCase event names for Cursor
// Agents Window / IDE, Cloud Agents, and cursor-agent (grok TUI deferred).
var cursorHookEvents = map[string]bool{
	"sessionStart":         true,
	"sessionEnd":           true,
	"preToolUse":           true,
	"postToolUse":          true,
	"postToolUseFailure":   true,
	"subagentStart":        true,
	"subagentStop":         true,
	"beforeShellExecution": true,
	"afterShellExecution":  true,
	"beforeMCPExecution":   true,
	"afterMCPExecution":    true,
	"beforeReadFile":       true,
	"afterFileEdit":        true,
	"beforeSubmitPrompt":   true,
	"preCompact":           true,
	"stop":                 true,
	"afterAgentResponse":   true,
	"afterAgentThought":    true,
	"beforeTabFileRead":    true,
	"afterTabFileEdit":     true,
	"workspaceOpen":        true,
}

var forbiddenCursorVars = []struct {
	token  string
	reason string
}{
	{"${PLUGIN_ROOT}", "use ${CURSOR_PLUGIN_ROOT} (Cursor does not expand ${PLUGIN_ROOT})"},
	{"${PLUGIN_DATA}", "Cursor does not expand ${PLUGIN_DATA}"},
	{"${CLAUDE_PLUGIN_ROOT}", "use ${CURSOR_PLUGIN_ROOT} in Cursor-native artifacts"},
}

// ValidateCursorArtifact validates body against Cursor's schema when target names
// a Cursor plugin manifest, hooks config, or MCP config; non-Cursor targets (such
// as .claude-plugin/plugin.json, hooks/hooks.json, or .mcp.json) return nil
// untouched. It never mutates body.
func ValidateCursorArtifact(target string, body []byte) error {
	clean := path.Clean(target)
	switch {
	case clean == ".cursor-plugin/plugin.json" || strings.HasSuffix(clean, "/.cursor-plugin/plugin.json"):
		return ValidateCursorPlugin(body)
	case clean == "cursor-hooks.json" || strings.HasSuffix(clean, "/cursor-hooks.json"):
		return ValidateCursorPluginHooks(body)
	case clean == ".cursor/hooks.json" || strings.HasSuffix(clean, "/.cursor/hooks.json"):
		return ValidateCursorHooks(body)
	case clean == "mcp.cursor.json" || strings.HasSuffix(clean, "/mcp.cursor.json"),
		clean == ".cursor/mcp.json" || strings.HasSuffix(clean, "/.cursor/mcp.json"):
		return ValidateCursorMCP(body)
	default:
		return nil
	}
}

// ValidateCursorPlugin validates a composed .cursor-plugin/plugin.json document.
func ValidateCursorPlugin(body []byte) error {
	obj, err := parseJSONObject(body)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrCursorSchema, err)
	}
	for _, forbidden := range []string{"dependencies", "channels", "headersHelper"} {
		if _, ok := obj.vals[forbidden]; ok {
			return fmt.Errorf("%w: .cursor-plugin/plugin.json must not declare Claude-only field %q", ErrCursorSchema, forbidden)
		}
	}
	nameVal, ok := obj.vals["name"]
	if !ok {
		return fmt.Errorf("%w: .cursor-plugin/plugin.json requires a \"name\" string", ErrCursorSchema)
	}
	name, ok := nameVal.(string)
	if !ok || !cursorPluginNameRe.MatchString(name) {
		return fmt.Errorf("%w: plugin \"name\" %v must be lowercase kebab-case starting and ending with an alphanumeric character", ErrCursorSchema, nameVal)
	}
	for _, field := range []string{"displayName", "version", "description", "homepage", "repository", "license"} {
		if v, exists := obj.vals[field]; exists {
			if _, ok := v.(string); !ok {
				return fmt.Errorf("%w: plugin %q must be a string", ErrCursorSchema, field)
			}
		}
	}
	if v, exists := obj.vals["logo"]; exists {
		s, ok := v.(string)
		if !ok {
			return fmt.Errorf("%w: plugin \"logo\" must be a string", ErrCursorSchema)
		}
		if !strings.HasPrefix(s, "http://") && !strings.HasPrefix(s, "https://") {
			if err := validateCursorRelPath("logo", s); err != nil {
				return err
			}
		}
	}
	if v, exists := obj.vals["author"]; exists {
		if err := validateCursorAuthor(v); err != nil {
			return err
		}
	}
	if v, exists := obj.vals["keywords"]; exists {
		if err := validateStringArray("keywords", v); err != nil {
			return err
		}
	}
	for _, field := range []string{"rules", "agents", "skills", "commands"} {
		if v, exists := obj.vals[field]; exists {
			if err := validateCursorPathOrPaths(field, v); err != nil {
				return err
			}
		}
	}
	if v, exists := obj.vals["hooks"]; exists {
		switch hv := v.(type) {
		case string:
			if err := validateCursorRelPath("hooks", hv); err != nil {
				return err
			}
		case *treeObject:
			if err := validateCursorHooksObj(hv, false, true); err != nil {
				return err
			}
		default:
			return fmt.Errorf("%w: plugin \"hooks\" must be a relative path string or inline hooks object", ErrCursorSchema)
		}
	}
	if v, exists := obj.vals["mcpServers"]; exists {
		if err := validateCursorPluginMCPField(v); err != nil {
			return err
		}
	}
	if v, exists := obj.vals["variables"]; exists {
		if err := validateCursorVariables(v); err != nil {
			return err
		}
	}
	return nil
}

// ValidateCursorHooks validates a Cursor hooks.json file (version 1, camelCase
// events, flat entries without Claude-style nesting or hook-level env).
func ValidateCursorHooks(body []byte) error {
	obj, err := parseJSONObject(body)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrCursorSchema, err)
	}
	return validateCursorHooksObj(obj, true, false)
}

// ValidateCursorPluginHooks validates a plugin cursor-hooks.json file: every
// ValidateCursorHooks rule plus plugin-hook command-only enforcement.
func ValidateCursorPluginHooks(body []byte) error {
	obj, err := parseJSONObject(body)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrCursorSchema, err)
	}
	return validateCursorHooksObj(obj, true, true)
}

// ValidateCursorMCP validates a composed mcp.cursor.json or .cursor/mcp.json file.
func ValidateCursorMCP(body []byte) error {
	obj, err := parseJSONObject(body)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrCursorSchema, err)
	}
	return validateCursorMCPObj(obj)
}

func validateCursorAuthor(v treeValue) error {
	obj, ok := v.(*treeObject)
	if !ok {
		return fmt.Errorf("%w: plugin \"author\" must be an object", ErrCursorSchema)
	}
	name, ok := obj.vals["name"].(string)
	if !ok || strings.TrimSpace(name) == "" {
		return fmt.Errorf("%w: plugin \"author.name\" must be a non-empty string", ErrCursorSchema)
	}
	if email, exists := obj.vals["email"]; exists {
		if _, ok := email.(string); !ok {
			return fmt.Errorf("%w: plugin \"author.email\" must be a string", ErrCursorSchema)
		}
	}
	return nil
}

func validateCursorVariables(v treeValue) error {
	obj, ok := v.(*treeObject)
	if !ok {
		return fmt.Errorf("%w: plugin \"variables\" must be a JSON Schema object", ErrCursorSchema)
	}
	if typ, ok := obj.vals["type"].(string); !ok || typ != "object" {
		return fmt.Errorf("%w: plugin \"variables.type\" must be \"object\"", ErrCursorSchema)
	}
	if _, ok := obj.vals["properties"].(*treeObject); !ok {
		return fmt.Errorf("%w: plugin \"variables.properties\" must be an object", ErrCursorSchema)
	}
	return nil
}

func validateCursorPathOrPaths(field string, v treeValue) error {
	switch tv := v.(type) {
	case string:
		return validateCursorRelPath(field, tv)
	case []treeValue:
		for i, item := range tv {
			s, ok := item.(string)
			if !ok {
				return fmt.Errorf("%w: plugin %q[%d] must be a relative path string", ErrCursorSchema, field, i)
			}
			if err := validateCursorRelPath(fmt.Sprintf("%s[%d]", field, i), s); err != nil {
				return err
			}
		}
		return nil
	default:
		return fmt.Errorf("%w: plugin %q must be a relative path string or array of strings", ErrCursorSchema, field)
	}
}

func validateCursorRelPath(field, p string) error {
	if p == "" {
		return fmt.Errorf("%w: plugin %q path must not be empty", ErrCursorSchema, field)
	}
	if strings.HasPrefix(p, "/") {
		return fmt.Errorf("%w: plugin %q path %q must be relative (no leading slash)", ErrCursorSchema, field, p)
	}
	if strings.ContainsRune(p, '\\') {
		return fmt.Errorf("%w: plugin %q path %q must use forward slashes", ErrCursorSchema, field, p)
	}
	for _, seg := range strings.Split(p, "/") {
		if seg == ".." {
			return fmt.Errorf("%w: plugin %q path %q must not contain \"..\"", ErrCursorSchema, field, p)
		}
	}
	return nil
}

func validateCursorPluginMCPField(v treeValue) error {
	switch tv := v.(type) {
	case string:
		return validateCursorRelPath("mcpServers", tv)
	case *treeObject:
		return validateCursorInlineMCP(tv)
	case []treeValue:
		for i, item := range tv {
			switch iv := item.(type) {
			case string:
				if err := validateCursorRelPath(fmt.Sprintf("mcpServers[%d]", i), iv); err != nil {
					return err
				}
			case *treeObject:
				if err := validateCursorInlineMCP(iv); err != nil {
					return err
				}
			default:
				return fmt.Errorf("%w: plugin \"mcpServers\"[%d] must be a path string or inline MCP object", ErrCursorSchema, i)
			}
		}
		return nil
	default:
		return fmt.Errorf("%w: plugin \"mcpServers\" must be a relative path string, object, or array", ErrCursorSchema)
	}
}

func validateCursorInlineMCP(obj *treeObject) error {
	if _, ok := obj.vals["channels"]; ok {
		return fmt.Errorf("%w: Cursor MCP config must not declare Claude-only \"channels\"", ErrCursorSchema)
	}
	if _, ok := obj.vals["mcpServers"]; ok {
		return validateCursorMCPObj(obj)
	}
	return validateCursorMCPServersMap(obj)
}

func validateCursorHooksObj(obj *treeObject, requireVersion, pluginOnly bool) error {
	verVal, hasVer := obj.vals["version"]
	if requireVersion && !hasVer {
		return fmt.Errorf("%w: cursor hooks require \"version\": 1", ErrCursorSchema)
	}
	if hasVer {
		num, ok := verVal.(json.Number)
		if !ok || num.String() != "1" {
			return fmt.Errorf("%w: cursor hooks \"version\" must be integer 1, got %v", ErrCursorSchema, verVal)
		}
	}
	hooksVal, ok := obj.vals["hooks"]
	if !ok {
		return fmt.Errorf("%w: cursor hooks require a \"hooks\" object", ErrCursorSchema)
	}
	hooksObj, ok := hooksVal.(*treeObject)
	if !ok {
		return fmt.Errorf("%w: cursor \"hooks\" must be an object", ErrCursorSchema)
	}
	for _, event := range hooksObj.keys {
		if !cursorHookEvents[event] {
			return fmt.Errorf("%w: unsupported Cursor hook event %q (must be a documented camelCase Cursor event)", ErrCursorSchema, event)
		}
		entries, ok := hooksObj.vals[event].([]treeValue)
		if !ok {
			return fmt.Errorf("%w: cursor hooks.%s must be an array", ErrCursorSchema, event)
		}
		for i, raw := range entries {
			if err := validateCursorHookEntry(event, i, raw, pluginOnly); err != nil {
				return err
			}
		}
	}
	return nil
}

func validateCursorHookEntry(event string, idx int, raw treeValue, pluginOnly bool) error {
	entry, ok := raw.(*treeObject)
	if !ok {
		return fmt.Errorf("%w: hooks.%s[%d] must be an object", ErrCursorSchema, event, idx)
	}
	if _, nested := entry.vals["hooks"]; nested {
		return fmt.Errorf("%w: hooks.%s[%d] uses Claude-style nested \"hooks\"; Cursor hooks must be flat entries", ErrCursorSchema, event, idx)
	}
	if _, hasEnv := entry.vals["env"]; hasEnv {
		return fmt.Errorf("%w: hooks.%s[%d] must not declare \"env\" (set env vars inline in \"command\")", ErrCursorSchema, event, idx)
	}
	hookType := "command"
	if tv, exists := entry.vals["type"]; exists {
		s, ok := tv.(string)
		if !ok || (s != "command" && s != "prompt") {
			return fmt.Errorf("%w: hooks.%s[%d].type must be \"command\" or \"prompt\"", ErrCursorSchema, event, idx)
		}
		hookType = s
	}
	if pluginOnly && hookType != "command" {
		return fmt.Errorf("%w: hooks.%s[%d].type=%q is not supported in plugin hooks (command only)", ErrCursorSchema, event, idx, hookType)
	}
	switch hookType {
	case "command":
		cmd, ok := entry.vals["command"].(string)
		if !ok || strings.TrimSpace(cmd) == "" {
			return fmt.Errorf("%w: hooks.%s[%d] requires a non-empty \"command\" string", ErrCursorSchema, event, idx)
		}
		if err := checkCursorVars(fmt.Sprintf("hooks.%s[%d].command", event, idx), cmd); err != nil {
			return err
		}
	case "prompt":
		prompt, ok := entry.vals["prompt"].(string)
		if !ok || strings.TrimSpace(prompt) == "" {
			return fmt.Errorf("%w: hooks.%s[%d] with type \"prompt\" requires a non-empty \"prompt\" string", ErrCursorSchema, event, idx)
		}
		if mv, exists := entry.vals["model"]; exists {
			if _, ok := mv.(string); !ok {
				return fmt.Errorf("%w: hooks.%s[%d].model must be a string", ErrCursorSchema, event, idx)
			}
		}
	}
	if mv, exists := entry.vals["matcher"]; exists {
		if _, ok := mv.(string); !ok {
			return fmt.Errorf("%w: hooks.%s[%d].matcher must be a string", ErrCursorSchema, event, idx)
		}
	}
	if fv, exists := entry.vals["failClosed"]; exists {
		if _, ok := fv.(bool); !ok {
			return fmt.Errorf("%w: hooks.%s[%d].failClosed must be a boolean", ErrCursorSchema, event, idx)
		}
	}
	if tv, exists := entry.vals["timeout"]; exists {
		num, ok := tv.(json.Number)
		if !ok {
			return fmt.Errorf("%w: hooks.%s[%d].timeout must be a positive number", ErrCursorSchema, event, idx)
		}
		f, err := num.Float64()
		if err != nil || f <= 0 {
			return fmt.Errorf("%w: hooks.%s[%d].timeout must be a positive number", ErrCursorSchema, event, idx)
		}
	}
	if lv, exists := entry.vals["loop_limit"]; exists {
		if _, isNull := lv.(nullValue); !isNull {
			num, ok := lv.(json.Number)
			if !ok {
				return fmt.Errorf("%w: hooks.%s[%d].loop_limit must be null or a non-negative integer", ErrCursorSchema, event, idx)
			}
			n, err := strconv.Atoi(num.String())
			if err != nil || n < 0 {
				return fmt.Errorf("%w: hooks.%s[%d].loop_limit must be null or a non-negative integer", ErrCursorSchema, event, idx)
			}
		}
	}
	return nil
}

func validateCursorMCPObj(obj *treeObject) error {
	if _, ok := obj.vals["channels"]; ok {
		return fmt.Errorf("%w: Cursor MCP config must not declare Claude-only \"channels\"", ErrCursorSchema)
	}
	serversVal, ok := obj.vals["mcpServers"]
	if !ok {
		return fmt.Errorf("%w: Cursor MCP config requires an \"mcpServers\" object", ErrCursorSchema)
	}
	serversObj, ok := serversVal.(*treeObject)
	if !ok {
		return fmt.Errorf("%w: \"mcpServers\" must be an object", ErrCursorSchema)
	}
	return validateCursorMCPServersMap(serversObj)
}

func validateCursorMCPServersMap(serversObj *treeObject) error {
	for _, name := range serversObj.keys {
		srv, ok := serversObj.vals[name].(*treeObject)
		if !ok {
			return fmt.Errorf("%w: mcpServers.%s must be an object", ErrCursorSchema, name)
		}
		if err := validateCursorMCPServer(name, srv); err != nil {
			return err
		}
	}
	return nil
}

func validateCursorMCPServer(name string, srv *treeObject) error {
	for _, forbidden := range []string{"headersHelper", "channels"} {
		if _, ok := srv.vals[forbidden]; ok {
			return fmt.Errorf("%w: mcpServers.%s must not declare Claude-only field %q", ErrCursorSchema, name, forbidden)
		}
	}
	_, hasCmd := srv.vals["command"]
	_, hasURL := srv.vals["url"]
	if !hasCmd && !hasURL {
		return fmt.Errorf("%w: mcpServers.%s must declare either \"command\" (stdio) or \"url\" (remote)", ErrCursorSchema, name)
	}
	if hasCmd && hasURL {
		return fmt.Errorf("%w: mcpServers.%s must not declare both \"command\" and \"url\"", ErrCursorSchema, name)
	}
	if hasCmd {
		return validateCursorMCPStdio(name, srv)
	}
	return validateCursorMCPRemote(name, srv)
}

func validateCursorMCPStdio(name string, srv *treeObject) error {
	cmd, ok := srv.vals["command"].(string)
	if !ok || strings.TrimSpace(cmd) == "" {
		return fmt.Errorf("%w: mcpServers.%s.command must be a non-empty string", ErrCursorSchema, name)
	}
	if err := checkCursorVars("mcpServers."+name+".command", cmd); err != nil {
		return err
	}
	if tv, exists := srv.vals["type"]; exists {
		if s, ok := tv.(string); !ok || s != "stdio" {
			return fmt.Errorf("%w: mcpServers.%s.type must be \"stdio\" for command servers", ErrCursorSchema, name)
		}
	}
	if av, exists := srv.vals["args"]; exists {
		arr, ok := av.([]treeValue)
		if !ok {
			return fmt.Errorf("%w: mcpServers.%s.args must be an array of strings", ErrCursorSchema, name)
		}
		for i, item := range arr {
			s, ok := item.(string)
			if !ok {
				return fmt.Errorf("%w: mcpServers.%s.args[%d] must be a string", ErrCursorSchema, name, i)
			}
			if err := checkCursorVars(fmt.Sprintf("mcpServers.%s.args[%d]", name, i), s); err != nil {
				return err
			}
		}
	}
	if ev, exists := srv.vals["env"]; exists {
		if err := validateCursorStringMap("mcpServers."+name+".env", ev); err != nil {
			return err
		}
	}
	for _, field := range []string{"envFile", "cwd"} {
		if fv, exists := srv.vals[field]; exists {
			s, ok := fv.(string)
			if !ok || strings.TrimSpace(s) == "" {
				return fmt.Errorf("%w: mcpServers.%s.%s must be a non-empty string", ErrCursorSchema, name, field)
			}
			if err := checkCursorVars("mcpServers."+name+"."+field, s); err != nil {
				return err
			}
		}
	}
	return nil
}

func validateCursorMCPRemote(name string, srv *treeObject) error {
	urlStr, ok := srv.vals["url"].(string)
	if !ok || strings.TrimSpace(urlStr) == "" {
		return fmt.Errorf("%w: mcpServers.%s.url must be a non-empty string", ErrCursorSchema, name)
	}
	if err := checkCursorVars("mcpServers."+name+".url", urlStr); err != nil {
		return err
	}
	if _, hasEnvFile := srv.vals["envFile"]; hasEnvFile {
		return fmt.Errorf("%w: mcpServers.%s.envFile is only supported on stdio servers, not remote HTTP/SSE", ErrCursorSchema, name)
	}
	if hv, exists := srv.vals["headers"]; exists {
		if err := validateCursorStringMap("mcpServers."+name+".headers", hv); err != nil {
			return err
		}
	}
	if av, exists := srv.vals["auth"]; exists {
		if err := validateCursorMCPAuth(name, av); err != nil {
			return err
		}
	}
	return nil
}

func validateCursorMCPAuth(name string, v treeValue) error {
	obj, ok := v.(*treeObject)
	if !ok {
		return fmt.Errorf("%w: mcpServers.%s.auth must be an object", ErrCursorSchema, name)
	}
	clientID, ok := obj.vals["CLIENT_ID"].(string)
	if !ok || strings.TrimSpace(clientID) == "" {
		return fmt.Errorf("%w: mcpServers.%s.auth.CLIENT_ID must be a non-empty string", ErrCursorSchema, name)
	}
	if err := checkCursorVars("mcpServers."+name+".auth.CLIENT_ID", clientID); err != nil {
		return err
	}
	if secret, exists := obj.vals["CLIENT_SECRET"]; exists {
		s, ok := secret.(string)
		if !ok {
			return fmt.Errorf("%w: mcpServers.%s.auth.CLIENT_SECRET must be a string", ErrCursorSchema, name)
		}
		if err := checkCursorVars("mcpServers."+name+".auth.CLIENT_SECRET", s); err != nil {
			return err
		}
	}
	if scopes, exists := obj.vals["scopes"]; exists {
		if err := validateStringArray("mcpServers."+name+".auth.scopes", scopes); err != nil {
			return err
		}
	}
	return nil
}

func validateCursorStringMap(field string, v treeValue) error {
	obj, ok := v.(*treeObject)
	if !ok {
		return fmt.Errorf("%w: %s must be an object", ErrCursorSchema, field)
	}
	for _, k := range obj.keys {
		s, ok := obj.vals[k].(string)
		if !ok {
			return fmt.Errorf("%w: %s.%s must be a string", ErrCursorSchema, field, k)
		}
		if err := checkCursorVars(field+"."+k, s); err != nil {
			return err
		}
	}
	return nil
}

func validateStringArray(field string, v treeValue) error {
	arr, ok := v.([]treeValue)
	if !ok {
		return fmt.Errorf("%w: %s must be an array of strings", ErrCursorSchema, field)
	}
	for i, item := range arr {
		if _, ok := item.(string); !ok {
			return fmt.Errorf("%w: %s[%d] must be a string", ErrCursorSchema, field, i)
		}
	}
	return nil
}

func checkCursorVars(field, s string) error {
	for _, f := range forbiddenCursorVars {
		if strings.Contains(s, f.token) {
			return fmt.Errorf("%w: %s contains %s: %s", ErrCursorSchema, field, f.token, f.reason)
		}
	}
	return nil
}
