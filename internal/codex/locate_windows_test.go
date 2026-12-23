package codex

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/yavuz-ozkan/hat/internal/run"
)

// TestMain lets a test start this test binary as node: it saves the arguments
// it was started with and exits.
func TestMain(m *testing.M) {
	if saveTo := os.Getenv("HAT_TEST_SAVE_ARGS"); saveTo != "" {
		args, _ := json.Marshal(os.Args[1:])
		if err := os.WriteFile(saveTo, args, 0o644); err != nil {
			os.Exit(100)
		}
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o755); err != nil {
		t.Fatal(err)
	}
}

// standInNode puts a copy of this test binary at path.
func standInNode(t *testing.T, path string) {
	t.Helper()
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	program, err := os.ReadFile(self)
	if err != nil {
		t.Fatal(err)
	}
	write(t, path, string(program))
}

// npmInstall is a folder laid out as npm install -g @openai/codex leaves
// one: the script cmd.exe runs, and the package beside it.
func npmInstall(t *testing.T) (dir, script string) {
	t.Helper()
	dir = t.TempDir()
	write(t, filepath.Join(dir, "codex.cmd"), "@echo off\r\n")
	script = filepath.Join(dir, "node_modules", "@openai", "codex", "bin", "codex.js")
	write(t, script, "// codex")
	return dir, script
}

// argumentsSeenBy starts program and returns the arguments it was given.
func argumentsSeenBy(t *testing.T, program run.Program, args ...string) []string {
	t.Helper()
	saved := filepath.Join(t.TempDir(), "args.json")
	if err := program.Attached(run.Env(map[string]string{"HAT_TEST_SAVE_ARGS": saved}), args); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(saved)
	if err != nil {
		t.Fatal(err)
	}
	var seen []string
	if err := json.Unmarshal(data, &seen); err != nil {
		t.Fatal(err)
	}
	return seen
}

func TestLocateRunsTheNpmInstallsScriptWithTheNodeBesideIt(t *testing.T) {
	dir, script := npmInstall(t)
	standInNode(t, filepath.Join(dir, "node.exe"))
	elsewhere := t.TempDir()
	standInNode(t, filepath.Join(elsewhere, "node.exe"))
	t.Setenv("PATH", dir+string(os.PathListSeparator)+elsewhere)

	program, err := locate()

	if err != nil || program.Path() != filepath.Join(dir, "node.exe") {
		t.Fatalf("locate = %q, %v, want the node beside the script", program.Path(), err)
	}
	if seen, want := argumentsSeenBy(t, program, "resume", "a b&c"), []string{script, "resume", "a b&c"}; !slices.Equal(seen, want) {
		t.Errorf("node was given %q, want %q", seen, want)
	}
}

func TestLocateFallsBackToTheNodeOnPath(t *testing.T) {
	dir, _ := npmInstall(t)
	elsewhere := t.TempDir()
	standInNode(t, filepath.Join(elsewhere, "node.exe"))
	t.Setenv("PATH", dir+string(os.PathListSeparator)+elsewhere)

	program, err := locate()

	if err != nil || program.Path() != filepath.Join(elsewhere, "node.exe") {
		t.Errorf("locate = %q, %v, want the node on PATH", program.Path(), err)
	}
}

func TestLocateStartsANativeCodexDirectly(t *testing.T) {
	dir, _ := npmInstall(t)
	native := filepath.Join(dir, "codex.exe")
	standInNode(t, native)
	t.Setenv("PATH", dir)

	program, err := locate()

	if err != nil || program.Path() != native {
		t.Fatalf("locate = %q, %v, want %s", program.Path(), err, native)
	}
	if seen := argumentsSeenBy(t, program, "resume"); !slices.Equal(seen, []string{"resume"}) {
		t.Errorf("codex was given %q, want only the arguments", seen)
	}
}

func TestLocateNamesTheMissingProgramBehindAScript(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, "codex.cmd"), "@echo off\r\n")
	t.Setenv("PATH", dir)

	_, err := locate()

	script := filepath.Join(dir, "node_modules", "@openai", "codex", "bin", "codex.js")
	if err == nil || !strings.Contains(err.Error(), filepath.Join(dir, "codex.cmd")) || !strings.Contains(err.Error(), script) || !strings.Contains(err.Error(), "Reinstall Codex with npm install -g @openai/codex") {
		t.Errorf("locate = %v, want both paths and the fix", err)
	}
}

func TestLocateSaysSoWhenTheScriptHasNoNodeToRunIt(t *testing.T) {
	dir, _ := npmInstall(t)
	t.Setenv("PATH", dir)

	_, err := locate()

	if err == nil || !strings.Contains(err.Error(), "needs Node.js") || !strings.Contains(err.Error(), "https://nodejs.org") {
		t.Errorf("locate = %v, want it to say Node.js is missing", err)
	}
}
