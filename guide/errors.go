package guide

import "errors"

// Sentinel error taxonomy. Every composition/fragment failure wraps one of these
// so callers (the CLI) can map them to exit codes without string matching. All of
// them denote invalid input (CLI exit 2); drift (STALE/MISSING, exit 1) is
// signalled by the commands, not by these sentinels.
var (
	// ErrCRLF is returned when input carries CR bytes. CRLF is a hard error and is
	// never silently normalized.
	ErrCRLF = errors.New("CRLF line endings are not supported (convert to LF)")

	// ErrUnknownFragment is an import naming a fragment no source knows.
	ErrUnknownFragment = errors.New("unknown fragment")

	// ErrKindMismatch is an import pulling a fragment of the wrong kind for the
	// artifact (e.g. a shell fragment into a markdown artifact).
	ErrKindMismatch = errors.New("fragment kind mismatch")

	// ErrShebangNotFirst is a composition piece other than the first that begins
	// with `#!`. Only the first piece of a .sh artifact may carry a shebang.
	ErrShebangNotFirst = errors.New("only the first piece of a shell artifact may begin with a shebang")

	// ErrTokenNoArg is a `{{token}}` in a fragment body with no matching entry
	// argument.
	ErrTokenNoArg = errors.New("fragment token has no matching entry argument")

	// ErrArgUnused is a layout entry argument that the fragment body never consumes.
	ErrArgUnused = errors.New("entry argument is not used by the fragment")

	// ErrUnknownExt is an unsupported artifact/fragment extension.
	ErrUnknownExt = errors.New("unsupported extension")

	// ErrUnsafePathChar is a repo path holding a character a real filename may not
	// carry — a control character (which would write an unparseable lock) or a
	// backslash.
	ErrUnsafePathChar = errors.New("unsafe character in path")

	// ErrUnsafePath is a repo path that escapes the repo, is absolute, or names a
	// directory where an artifact was required.
	ErrUnsafePath = errors.New("unsafe path")

	// ErrHandwrittenOverwrite is a render refusing to clobber a handwritten file
	// cc-guides does not manage (no marker, not in the lock).
	ErrHandwrittenOverwrite = errors.New("refusing to overwrite a handwritten file cc-guides does not manage")

	// ErrDroppedArtifact is a full render refusing to stop managing an artifact the
	// lock records whose file is still on disk — the shape a renamed artifact dir
	// takes when its `target` key was never added.
	ErrDroppedArtifact = errors.New("refusing to stop managing an artifact still on disk")

	// ErrJSONParse is a JSON fragment that is not well-formed or carries trailing data.
	ErrJSONParse = errors.New("invalid JSON fragment")

	// ErrJSONNotObject is a JSON fragment whose root value is not an object.
	ErrJSONNotObject = errors.New("JSON fragment root must be an object")

	// ErrYAMLParse is a YAML fragment that is not well-formed YAML.
	ErrYAMLParse = errors.New("invalid YAML fragment")

	// ErrShellParse is a shell fragment that is not well-formed under the grammar.
	ErrShellParse = errors.New("invalid shell fragment")

	// ErrTOMLParse is a TOML fragment that is not well-formed under the grammar.
	ErrTOMLParse = errors.New("invalid TOML fragment")

	// ErrTOMLDecode is a TOML fragment (or a composed TOML artifact) that the strict
	// decoder rejects — most usefully a table defined twice, which the grammar accepts
	// but TOML semantics forbid.
	ErrTOMLDecode = errors.New("invalid TOML")

	// ErrTOMLRootKey is a TOML fragment after the first that opens with a bare
	// root-level key. TOML table context persists across a concatenation boundary, so
	// such a key would be silently re-scoped into the preceding fragment's trailing
	// table; a later fragment must open with a [table] header.
	ErrTOMLRootKey = errors.New("toml fragment after the first must open with a [table] header")

	// ErrCursorSchema is a composed Cursor plugin, hooks, or MCP artifact that
	// violates Cursor's schema (e.g. Claude-only fields, PascalCase hook events,
	// nested hook blocks, or unsupported variable syntax).
	ErrCursorSchema = errors.New("invalid Cursor artifact schema")
)
