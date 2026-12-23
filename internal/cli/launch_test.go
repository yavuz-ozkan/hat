package cli

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/yavuz-ozkan/hat/internal/fakecodex"
)

// launched is one run of hat in its own process. On Unix hat replaces itself
// with the tool, which would end a test running it in-process.
type launched struct {
	code           int
	stdout, stderr string
	calls          []claudeCall
	codexCalls     []fakecodex.Call
}

// standIn puts a copy of this test binary at path, where TestMain acts as the
// tool the copy is named for.
func standIn(t *testing.T, path string) {
	t.Helper()
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	program, err := os.ReadFile(self)
	if err != nil {
		t.Fatal(err)
	}
	mustWrite(t, path, string(program))
	if err := os.Chmod(path, 0o755); err != nil {
		t.Fatal(err)
	}
}

func installStandInClaude(t *testing.T, h harness) {
	t.Helper()
	name := "claude"
	if runtime.GOOS == "windows" {
		name = "claude.exe"
	}
	standIn(t, filepath.Join(h.layout.Home, ".local", "bin", name))
}

// launch is how a test runs hat in its own process.
type launch struct {
	// dir is the folder hat starts in. Empty means a new one outside git.
	dir string
	// answer is what the person types if hat asks a question.
	answer string
	// env is added to an environment with no ambient credentials.
	env []string
}

// launchHat runs hat with args in a folder outside git, with no ambient
// credentials unless extraEnv sets them. It picks Claude if hat asks which
// tool a new account is for.
func launchHat(t *testing.T, h harness, extraEnv []string, args ...string) launched {
	t.Helper()
	return launch{answer: "claude\n", env: extraEnv}.hat(t, h, args...)
}

func (l launch) hat(t *testing.T, h harness, args ...string) launched {
	t.Helper()
	logs := t.TempDir()
	claudeLog, codexLog := filepath.Join(logs, "claude-calls.jsonl"), filepath.Join(logs, "codex-calls.jsonl")
	cmd := exec.Command(os.Args[0], args...)
	cmd.Dir = l.dir
	if cmd.Dir == "" {
		cmd.Dir = t.TempDir()
	}
	for _, kv := range os.Environ() {
		name, _, _ := strings.Cut(kv, "=")
		if !slices.Contains(h.claude.AmbientCredentials, strings.ToUpper(name)) {
			cmd.Env = append(cmd.Env, kv)
		}
	}
	cmd.Env = append(cmd.Env, "PATH="+h.bin, "HAT_TEST_HOME="+h.layout.Home, "HAT_TEST_CLAUDE_LOG="+claudeLog, "FAKECODEX_LOG="+codexLog)
	cmd.Env = append(cmd.Env, l.env...)
	var stdout, stderr bytes.Buffer
	cmd.Stdin, cmd.Stdout, cmd.Stderr = strings.NewReader(l.answer), &stdout, &stderr

	err := cmd.Run()

	var exited *exec.ExitError
	if err != nil && !errors.As(err, &exited) {
		t.Fatal(err)
	}
	codexCalls, err := fakecodex.ReadCalls(codexLog)
	if err != nil {
		t.Fatal(err)
	}
	return launched{code: cmd.ProcessState.ExitCode(), stdout: stdout.String(), stderr: stderr.String(), calls: readClaudeCalls(t, claudeLog), codexCalls: codexCalls}
}

func readClaudeCalls(t *testing.T, path string) []claudeCall {
	t.Helper()
	file, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	var calls []claudeCall
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		var call claudeCall
		if err := json.Unmarshal(scanner.Bytes(), &call); err != nil {
			t.Fatal(err)
		}
		calls = append(calls, call)
	}
	return calls
}

func checkStartedAsTheAccount(t *testing.T, h harness, call claudeCall) {
	t.Helper()
	workDir := h.claude.Home.AccountDir("work")
	if call.ConfigDir != workDir {
		t.Errorf("CLAUDE_CONFIG_DIR = %q, want %q", call.ConfigDir, workDir)
	}
	if call.BrowserSession != "hat-work" || call.BrowserProfile != filepath.Join(workDir, "browser-profile") {
		t.Errorf("agent-browser session %q, profile %q", call.BrowserSession, call.BrowserProfile)
	}
	if len(call.Args) != 4 || call.Args[0] != "--settings" || !strings.Contains(call.Args[1], "autoMemoryDirectory") || !slices.Equal(call.Args[2:], []string{"--resume", "a b&c"}) {
		t.Errorf("args = %q, want hat's --settings, then the person's own arguments", call.Args)
	}
}

func TestLaunchSignsANewAccountInThenStartsClaudeAsIt(t *testing.T) {
	h := newHarness(t)
	installStandInClaude(t, h)

	run := launchHat(t, h, nil, "work", "--resume", "a b&c")

	if run.code != claudeExitCode {
		t.Fatalf("exit %d, want Claude's %d; stderr %s", run.code, claudeExitCode, run.stderr)
	}
	if len(run.calls) != 3 || !slices.Equal(run.calls[0].Args, []string{"auth", "login", "--claudeai"}) || !slices.Equal(run.calls[1].Args, []string{"auth", "status"}) {
		t.Fatalf("calls = %+v, want sign-in, then a check, then Claude", run.calls)
	}
	for _, call := range run.calls[:2] {
		if call.ConfigDir != h.claude.Home.AccountDir("work") {
			t.Errorf("signed in with CLAUDE_CONFIG_DIR = %q", call.ConfigDir)
		}
	}
	checkStartedAsTheAccount(t, h, run.calls[2])
	if want := "First run for 'work'. A browser window will open: sign in with the work account.\n"; run.stdout != want {
		t.Errorf("printed %q, want %q", run.stdout, want)
	}
}

func TestLaunchStartsAnExistingAccountWithoutSigningIn(t *testing.T) {
	h := newHarness(t)
	installStandInClaude(t, h)
	work := h.created(t, "work")
	if err := h.app.prepare(work); err != nil {
		t.Fatal(err)
	}
	mustWrite(t, work.SignInFile(), "{}")

	run := launchHat(t, h, nil, "work", "--resume", "a b&c")

	if run.code != claudeExitCode || len(run.calls) != 1 {
		t.Fatalf("exit %d, calls %+v; stderr %s", run.code, run.calls, run.stderr)
	}
	checkStartedAsTheAccount(t, h, run.calls[0])
	if run.stderr != "" || run.stdout != "" {
		t.Errorf("asked, warned, or greeted with nothing new: %s%s", run.stdout, run.stderr)
	}
}

func TestLaunchWarnsThatAmbientCredentialsWinOverTheAccount(t *testing.T) {
	h := newHarness(t)
	installStandInClaude(t, h)

	run := launchHat(t, h, []string{"ANTHROPIC_API_KEY=sk-test"}, "work")

	if !strings.Contains(run.stderr, "ANTHROPIC_API_KEY is set, so Claude Code uses it instead of work's own sign-in") || strings.Contains(run.stderr, "sk-test") {
		t.Errorf("stderr = %s", run.stderr)
	}
	if run.code != claudeExitCode {
		t.Errorf("exit %d; the warning shouldn't stop Claude", run.code)
	}
}

func TestLaunchSaysToRunClaudeOnceWhenMainIsFresh(t *testing.T) {
	h := newHarness(t)
	installStandInClaude(t, h)
	if err := os.RemoveAll(filepath.Join(h.claude.Home.Main, "projects")); err != nil {
		t.Fatal(err)
	}

	run := launchHat(t, h, nil, "work")

	if !strings.Contains(run.stderr, "run plain claude once first") || run.code != claudeExitCode {
		t.Errorf("exit %d, stderr = %s", run.code, run.stderr)
	}
}
