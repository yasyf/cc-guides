package cli

import (
	"context"
	"strings"
	"testing"

	"github.com/yasyf/cc-guides/lockfile"
)

func TestLockDiffPinsOnly(t *testing.T) {
	const headers = "diff --git a/.claude/fragments/cc-guides.lock b/.claude/fragments/cc-guides.lock\n" +
		"index 1111111..2222222 100644\n" +
		"--- a/.claude/fragments/cc-guides.lock\n" +
		"+++ b/.claude/fragments/cc-guides.lock\n"

	tests := []struct {
		name string
		diff string
		want bool
	}{
		{
			name: "version-only bump",
			diff: headers +
				"@@ -2 +2 @@\n" +
				"-version = \"0.1.16\"\n" +
				"+version = \"0.1.17\"\n",
			want: false,
		},
		{
			name: "commit-only bump",
			diff: headers +
				"@@ -9 +9 @@\n" +
				"-commit = \"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa\"\n" +
				"+commit = \"bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb\"\n",
			want: true,
		},
		{
			name: "local commit repair",
			diff: headers +
				"@@ -9 +9 @@\n" +
				"-commit = \"local\"\n" +
				"+commit = \"bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb\"\n",
			want: false,
		},
		{
			name: "semantic — spec changed",
			diff: headers +
				"@@ -7 +7 @@\n" +
				"-spec = \"github:yasyf/cc-skills@main\"\n" +
				"+spec = \"github:yasyf/cc-skills@next\"\n",
			want: false,
		},
		{
			name: "semantic — artifacts changed",
			diff: headers +
				"@@ -4 +4 @@\n" +
				"-artifacts = [\"AGENTS.md\"]\n" +
				"+artifacts = [\"AGENTS.md\", \"CLAUDE.md\"]\n",
			want: false,
		},
		{
			name: "semantic — schema changed",
			diff: headers +
				"@@ -2 +2 @@\n" +
				"-schema = 1\n" +
				"+schema = 2\n",
			want: false,
		},
		{
			name: "semantic — new source table header",
			diff: headers +
				"@@ -10 +11,4 @@\n" +
				"+[sources.team]\n" +
				"+spec = \"github:acme/g//g@v1\"\n" +
				"+commit = \"cccccccccccccccccccccccccccccccccccccccc\"\n",
			want: false,
		},
		{
			name: "mixed version and commit pins",
			diff: headers +
				"@@ -2 +2 @@\n" +
				"-version = \"0.1.16\"\n" +
				"+version = \"0.1.17\"\n" +
				"@@ -9 +9 @@\n" +
				"-commit = \"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa\"\n" +
				"+commit = \"bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb\"\n",
			want: false,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := lockDiffPinsOnly(tt.diff); got != tt.want {
				t.Errorf("lockDiffPinsOnly = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestSourcePins(t *testing.T) {
	tests := []struct {
		name string
		lock string
		want string
	}{
		{
			name: "two sources, alias order",
			lock: "# Written by 'cc-guides render' — do not edit.\n" +
				"schema = 1\nversion = \"0.1.17\"\nartifacts = [\"AGENTS.md\"]\n\n" +
				"[sources.cc-skills]\nspec = \"github:yasyf/cc-skills@main\"\n" +
				"commit = \"abcdef0123456789abcdef0123456789abcdef01\"\n\n" +
				"[sources.team]\nspec = \"github:acme/g//g@v1\"\n" +
				"commit = \"0123456789abcdef0123456789abcdef01234567\"\n",
			want: "cc-skills@abcdef012345,team@0123456789ab",
		},
		{
			name: "local pin kept whole (shorter than 12)",
			lock: "schema = 1\nversion = \"dev\"\nartifacts = [\"AGENTS.md\"]\n\n" +
				"[sources.cc-skills]\nspec = \"github:yasyf/cc-skills@main\"\ncommit = \"local\"\n",
			want: "cc-skills@local",
		},
		{
			name: "import-free lock yields empty",
			lock: "schema = 1\nversion = \"0.1.17\"\nartifacts = [\"AGENTS.md\"]\n",
			want: "",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := sourcePins([]byte(tt.lock)); got != tt.want {
				t.Errorf("sourcePins = %q, want %q", got, tt.want)
			}
		})
	}
}

// TestSourcePinsMatchesEncodedLock guards the pins builder against drift in the
// lock's on-disk format by running it over a real lockfile.Encode() output.
func TestSourcePinsMatchesEncodedLock(t *testing.T) {
	lk := &lockfile.Lock{
		Schema:    1,
		Version:   "0.1.17",
		Artifacts: []string{"AGENTS.md"},
		Sources: map[string]lockfile.SourcePin{
			"cc-skills": {Spec: "github:yasyf/cc-skills@main", Commit: strings.Repeat("a", 40)},
			"team":      {Spec: "github:acme/g//g@v1", Commit: strings.Repeat("b", 40)},
		},
	}
	want := "cc-skills@" + strings.Repeat("a", 12) + ",team@" + strings.Repeat("b", 12)
	if got := sourcePins(lk.Encode()); got != want {
		t.Fatalf("sourcePins over encoded lock = %q, want %q", got, want)
	}
}

// TestGitPushDetachedHead: CI checks out the exact caller commit (detached HEAD),
// where a bare `git push` has no upstream — the explicit refspec must land it.
func TestGitPushDetachedHead(t *testing.T) {
	ctx := context.Background()
	origin := t.TempDir()
	work := t.TempDir()
	git := func(dir string, args ...string) {
		t.Helper()
		if err := mustGit(ctx, dir, args...); err != nil {
			t.Fatal(err)
		}
	}
	git(origin, "init", "--bare", "--initial-branch=main", ".")
	git(work, "init", "--initial-branch=main", ".")
	git(work, "config", "user.name", "test")
	git(work, "config", "user.email", "test@example.com")
	git(work, "remote", "add", "origin", origin)
	git(work, "commit", "--allow-empty", "-m", "seed")
	git(work, "push", "origin", "main")
	head, err := gitCapture(ctx, work, "rev-parse", "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	git(work, "checkout", "--detach", strings.TrimSpace(head))
	git(work, "commit", "--allow-empty", "-m", "re-render")

	ok, err := gitPush(ctx, work, "main")
	if err != nil {
		t.Fatal(err)
	}
	if !ok {
		t.Fatal("push from detached HEAD was rejected")
	}
	originMain, err := gitCapture(ctx, origin, "rev-parse", "main")
	if err != nil {
		t.Fatal(err)
	}
	workHead, err := gitCapture(ctx, work, "rev-parse", "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(originMain) != strings.TrimSpace(workHead) {
		t.Fatalf("origin main = %q, want %q", strings.TrimSpace(originMain), strings.TrimSpace(workHead))
	}
}

func TestRenderCommitMessage(t *testing.T) {
	tests := []struct {
		name  string
		pins  string
		paths []string
		want  string
	}{
		{
			name:  "AGENTS.md and lock only skips CI",
			pins:  "cc-skills@abcdef012345",
			paths: []string{"AGENTS.md", lockfile.Path},
			want:  "chore: re-render guides (cc-guides 0.1.56, sources cc-skills@abcdef012345) [skip ci]",
		},
		{
			name:  "all doc-only paths skips CI",
			pins:  "cc-skills@abcdef012345",
			paths: []string{"AGENTS.md", "CLAUDE.md", lockfile.Path},
			want:  "chore: re-render guides (cc-guides 0.1.56, sources cc-skills@abcdef012345) [skip ci]",
		},
		{
			name:  "lock only skips CI",
			pins:  "cc-skills@abcdef012345",
			paths: []string{lockfile.Path},
			want:  "chore: re-render guides (cc-guides 0.1.56, sources cc-skills@abcdef012345) [skip ci]",
		},
		{
			name:  "no sources renders none",
			pins:  "",
			paths: []string{"CLAUDE.md"},
			want:  "chore: re-render guides (cc-guides 0.1.56, sources none) [skip ci]",
		},
		{
			name:  "settings alongside docs triggers CI",
			pins:  "cc-skills@abcdef012345",
			paths: []string{".claude/settings.json", "AGENTS.md", lockfile.Path},
			want:  "chore: re-render guides (cc-guides 0.1.56, sources cc-skills@abcdef012345)",
		},
		{
			name:  "mcp.json triggers CI",
			pins:  "cc-skills@abcdef012345",
			paths: []string{".mcp.json", lockfile.Path},
			want:  "chore: re-render guides (cc-guides 0.1.56, sources cc-skills@abcdef012345)",
		},
		{
			name:  "workflow triggers CI",
			pins:  "cc-skills@abcdef012345",
			paths: []string{".github/workflows/ci.yml", lockfile.Path},
			want:  "chore: re-render guides (cc-guides 0.1.56, sources cc-skills@abcdef012345)",
		},
		{
			name:  "nested AGENTS.md triggers CI",
			pins:  "cc-skills@abcdef012345",
			paths: []string{"docs/AGENTS.md", lockfile.Path},
			want:  "chore: re-render guides (cc-guides 0.1.56, sources cc-skills@abcdef012345)",
		},
		{
			name:  "empty paths triggers CI",
			pins:  "cc-skills@abcdef012345",
			paths: nil,
			want:  "chore: re-render guides (cc-guides 0.1.56, sources cc-skills@abcdef012345)",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := renderCommitMessage("0.1.56", tt.pins, tt.paths); got != tt.want {
				t.Errorf("renderCommitMessage = %q, want %q", got, tt.want)
			}
		})
	}
}
