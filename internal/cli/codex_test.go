package cli

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/yavuz-ozkan/hat/internal/account"
	"github.com/yavuz-ozkan/hat/internal/fakecodex"
	"github.com/yavuz-ozkan/hat/internal/memory"
	"github.com/yavuz-ozkan/hat/internal/share"
)

// keepsSignInInItsFolder is what every start of Codex leads with.
var keepsSignInInItsFolder = []string{"-c", `cli_auth_credentials_store="file"`}

func installStandInCodex(t *testing.T, h harness) {
	t.Helper()
	name := "codex"
	if runtime.GOOS == "windows" {
		name = "codex.exe"
	}
	standIn(t, filepath.Join(h.bin, name))
}

// harnessWithCodex is a home where plain codex has run, with the stand-in
// Codex as the one on PATH.
func harnessWithCodex(t *testing.T) harness {
	t.Helper()
	h := newHarness(t)
	installStandInCodex(t, h)
	mustWrite(t, filepath.Join(h.codex.Home.Main, "config.toml"), "model = \"shared\"\n")
	mustWrite(t, filepath.Join(h.codex.Home.Main, "skills", "a-skill", "SKILL.md"), "a shared skill")
	return h
}

// signedInCodexAccount is a Codex account as its first run leaves it. Its
// sign-in file is written the way Claude writes one, so code that treated it
// as a Claude account would find a token to send or to report on.
func (h harness) signedInCodexAccount(t *testing.T, name string) account.Account {
	t.Helper()
	acct, err := h.app.Accounts.Create(mustName(t, name), h.codex)
	if err != nil {
		t.Fatal(err)
	}
	if err := h.app.prepare(acct); err != nil {
		t.Fatal(err)
	}
	mustWrite(t, acct.SignInFile(), signedIn("made-up-codex-token"))
	return acct
}

// projectFolder is a folder to start hat in, and where its notes live.
func projectFolder(t *testing.T, h harness) (dir, notes string) {
	t.Helper()
	dir = t.TempDir()
	notes, ok := h.app.Memory.StoreFor(dir).Dir()
	if !ok {
		t.Fatalf("no memory folder for %s", dir)
	}
	return dir, notes
}

// checkCodexStartedAs checks the environment a Codex start gets and returns
// its settings, having checked that hat's arguments are those settings and
// nothing else in front of the person's own.
func checkCodexStartedAs(t *testing.T, h harness, call fakecodex.Call, name string, settings []string, own ...string) map[string]any {
	t.Helper()
	dir := h.codex.Home.AccountDir(name)
	wantEnv := map[string]string{"CODEX_HOME": dir, "AGENT_BROWSER_SESSION": "hat-" + name, "AGENT_BROWSER_PROFILE": filepath.Join(dir, "browser-profile")}
	for variable, want := range wantEnv {
		if call.Env[variable] != want {
			t.Errorf("%s = %q, want %q", variable, call.Env[variable], want)
		}
	}
	var keys []string
	for i := 0; i+1 < len(call.Args)-len(own); i += 2 {
		key, _, _ := strings.Cut(call.Args[i+1], "=")
		if call.Args[i] != "-c" {
			t.Fatalf("args = %q, want only -c settings in front of the person's own", call.Args)
		}
		keys = append(keys, key)
	}
	if !slices.Equal(keys, settings) || !slices.Equal(call.Args[2*len(keys):], own) {
		t.Fatalf("hat passed the settings %q and then %q, want %q and then %q", keys, call.Args[2*len(keys):], settings, own)
	}
	if !slices.Equal(call.Args[:2], keepsSignInInItsFolder) || len(call.TakenLiterally) != 0 {
		t.Errorf("args start %q; settings Codex couldn't read as TOML: %q", call.Args[:2], call.TakenLiterally)
	}
	return call.Config
}

var memorySettings = []string{"cli_auth_credentials_store", "developer_instructions", "sandbox_workspace_write.writable_roots"}

func TestCreatingACodexAccountSignsItInThenStartsCodexAsIt(t *testing.T) {
	h := harnessWithCodex(t)
	installStandInClaude(t, h)
	if err := h.app.prepare(h.created(t, "work")); err != nil {
		t.Fatal(err)
	}

	run := launch{answer: "codex\n"}.hat(t, h, "side", "resume", "--last")

	if run.code != fakecodex.ExitCode || len(run.codexCalls) != 3 || len(run.calls) != 0 {
		t.Fatalf("exit %d, Codex calls %+v, Claude calls %+v; stderr %s", run.code, run.codexCalls, run.calls, run.stderr)
	}
	signIn, check := slices.Concat(keepsSignInInItsFolder, []string{"login"}), slices.Concat(keepsSignInInItsFolder, []string{"login", "status"})
	if !slices.Equal(run.codexCalls[0].Args, signIn) || !slices.Equal(run.codexCalls[1].Args, check) {
		t.Errorf("signed in with %q then %q, want %q then %q", run.codexCalls[0].Args, run.codexCalls[1].Args, signIn, check)
	}
	for _, call := range run.codexCalls[:2] {
		if call.Env["CODEX_HOME"] != h.codex.Home.AccountDir("side") {
			t.Errorf("signed in with CODEX_HOME = %q", call.Env["CODEX_HOME"])
		}
	}
	checkCodexStartedAs(t, h, run.codexCalls[2], "side", memorySettings, "resume", "--last")
	wantAsked := "There's no account named side. Your accounts: work (Claude).\nCreate side? Type claude or codex to pick its tool, or press Enter to cancel: "
	if run.stderr != wantAsked {
		t.Errorf("asked %q, want %q", run.stderr, wantAsked)
	}
	wantSaid := "First run for 'side'. Codex will open a browser window: sign in with the account side should use.\n" +
		"side shares settings, instructions, and skills with plain codex, and this project's memory with Claude.\n" +
		"Its sessions are its own: only side can resume a session side started.\n"
	if run.stdout != wantSaid {
		t.Errorf("said %q, want %q", run.stdout, wantSaid)
	}
}

func TestASignInThatDidNotTakeStartsNoSession(t *testing.T) {
	h := harnessWithCodex(t)

	run := launch{answer: "codex\n", env: []string{"FAKECODEX=sign-in-abandoned"}}.hat(t, h, "side")

	if want := "hat: Sign-in didn't finish (exit status 1). Run hat side again to retry.\n"; run.code != exitFailed || !strings.HasSuffix(run.stderr, want) {
		t.Errorf("exit %d, stderr %q, want it to end %q", run.code, run.stderr, want)
	}
	if len(run.codexCalls) != 2 || strings.Contains(run.stdout, "side shares settings") {
		t.Errorf("Codex was started %d times and hat said %q, want the two sign-in steps and no welcome", len(run.codexCalls), run.stdout)
	}
	if !h.madeByHat(t, "side") {
		t.Error("the account is gone, so hat side can't retry the sign-in")
	}
}

func TestASecondCodexStartNeitherAsksNorSignsIn(t *testing.T) {
	h := harnessWithCodex(t)
	h.signedInCodexAccount(t, "side")

	run := launch{}.hat(t, h, "side", "exec", "a b&c")

	if run.code != fakecodex.ExitCode || len(run.codexCalls) != 1 {
		t.Fatalf("exit %d, calls %+v; stderr %s", run.code, run.codexCalls, run.stderr)
	}
	checkCodexStartedAs(t, h, run.codexCalls[0], "side", memorySettings, "exec", "a b&c")
	if run.stdout != "" || run.stderr != "" {
		t.Errorf("asked, warned, or greeted with nothing new: %s%s", run.stdout, run.stderr)
	}
}

func TestACodexAccountSharesPlainCodexsSettingsAndKeepsItsOwnSignIn(t *testing.T) {
	h := harnessWithCodex(t)
	mustWrite(t, filepath.Join(h.codex.Home.Main, "my-skill-data", "board.json"), "{}")
	mustWrite(t, h.layout.ConfigFile, `{"alsoShare":["my-skill-data"]}`)

	side := h.signedInCodexAccount(t, "side")

	for _, shared := range []string{"config.toml", "skills"} {
		if !share.IsLinkTo(filepath.Join(side.Dir, shared), filepath.Join(h.codex.Home.Main, shared)) {
			t.Errorf("%s isn't linked to plain codex's", shared)
		}
	}
	if _, err := os.Lstat(filepath.Join(side.Dir, "my-skill-data")); !os.IsNotExist(err) {
		t.Errorf("alsoShare, which names items in Claude's folder, linked one into a Codex account: %v", err)
	}
	if info, err := os.Lstat(side.SignInFile()); err != nil || !info.Mode().IsRegular() {
		t.Errorf("the sign-in isn't a file of the account's own: %v", err)
	}
}

func TestCodexGetsTheMemoryIndexByteForByte(t *testing.T) {
	h := harnessWithCodex(t)
	h.signedInCodexAccount(t, "side")
	dir, notes := projectFolder(t, h)
	index := "- [Quotes](quotes.md) - ''' and \"\"\" and 'one' \"two\"\n" +
		"- [Paths](paths.md) - C:\\dev\\git\\hat and \\\\server\\share\\ and a trailing \\\n" +
		"- [Shell](shell.md) - a & b | c > d < e ^ f %PATH% $(whoami) `id` !x!\r\n" +
		"- [Control](control.md) - bell \a escape \x1b delete \x7f tab \t.\n" +
		"- [Türkçe](turkce.md) - ığüşöç İĞÜŞÖÇ, 日本語, and 🧢\n" +
		"developer_instructions=\"not a setting\"\n"
	mustWrite(t, filepath.Join(notes, "MEMORY.md"), index)

	run := launch{dir: dir}.hat(t, h, "side")

	if len(run.codexCalls) != 1 {
		t.Fatalf("calls %+v; stderr %s", run.codexCalls, run.stderr)
	}
	config := checkCodexStartedAs(t, h, run.codexCalls[0], "side", memorySettings)
	briefing, _ := config["developer_instructions"].(string)
	rules, handed, found := strings.Cut(briefing, "\n## MEMORY.md as this session started\n")
	if !found || handed != index {
		t.Errorf("Codex was handed the index %q, want %q", handed, index)
	}
	if !strings.HasPrefix(rules, "# Shared memory\n") || !strings.Contains(rules, "It is the folder "+notes+". ") || !strings.Contains(rules, "\n  source: codex\n") {
		t.Errorf("the rules ahead of the index are %q", rules)
	}
	if roots, _ := config["sandbox_workspace_write.writable_roots"].([]any); len(roots) != 1 || roots[0] != notes {
		t.Errorf("Codex may write in %v, want only %s", config["sandbox_workspace_write.writable_roots"], notes)
	}
	if run.stderr != "" {
		t.Errorf("warned with nothing wrong: %s", run.stderr)
	}
}

func TestAProjectWithNoNotesGetsAnEmptyFolderAndNoIndex(t *testing.T) {
	h := harnessWithCodex(t)
	h.signedInCodexAccount(t, "side")
	dir, notes := projectFolder(t, h)

	run := launch{dir: dir}.hat(t, h, "side")

	if len(run.codexCalls) != 1 {
		t.Fatalf("calls %+v; stderr %s", run.codexCalls, run.stderr)
	}
	briefing, _ := checkCodexStartedAs(t, h, run.codexCalls[0], "side", memorySettings)["developer_instructions"].(string)
	if !strings.HasSuffix(briefing, "\n## MEMORY.md as this session started\nThere are no notes yet.") {
		t.Errorf("briefing ends %q", briefing[max(0, len(briefing)-120):])
	}
	if entries, err := os.ReadDir(notes); err != nil || len(entries) != 0 {
		t.Errorf("the notes folder holds %v (%v), want it there and empty: hat writes no note and no index", entries, err)
	}
}

func TestAnIndexTooBigForACommandLineIsPointedAtInstead(t *testing.T) {
	h := harnessWithCodex(t)
	h.signedInCodexAccount(t, "side")
	dir, notes := projectFolder(t, h)
	// Past what Windows carries on a whole line and Linux in one argument.
	mustWrite(t, filepath.Join(notes, "MEMORY.md"), strings.Repeat("- [A note](a-note.md) - when it matters\n", 200_000/40))

	run := launch{dir: dir}.hat(t, h, "side", "resume")

	if run.code != fakecodex.ExitCode || len(run.codexCalls) != 1 {
		t.Fatalf("exit %d, calls %d; stderr %s", run.code, len(run.codexCalls), run.stderr)
	}
	briefing, _ := checkCodexStartedAs(t, h, run.codexCalls[0], "side", memorySettings, "resume")["developer_instructions"].(string)
	if strings.Contains(briefing, "a-note.md") || !strings.Contains(briefing, "Read MEMORY.md in that folder yourself") || !strings.Contains(briefing, "It is the folder "+notes+". ") {
		t.Errorf("briefing = %q, want the rules and where the index is, without the index", briefing)
	}
	wantNote := "hat: note: this project's memory index is 195 KB, too long to hand to Codex on a command line, so Codex was told where it is and reads it itself, which costs it a few extra steps per question. Trimming MEMORY.md in " + notes + " brings it back.\n"
	if run.stderr != wantNote {
		t.Errorf("stderr = %q, want %q", run.stderr, wantNote)
	}
}

// folderWithAPathTooLongToKey is a folder whose path is past the length where
// Claude names a project's memory by a hash hat can't follow.
func folderWithAPathTooLongToKey(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	for len(memory.Key(dir)) <= 200 {
		dir = filepath.Join(dir, strings.Repeat("a", 40))
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Skipf("the filesystem refused a path that long: %v", err)
	}
	return dir
}

func TestAFolderTooLongToKeyStartsCodexWithoutTheSharedMemory(t *testing.T) {
	h := harnessWithCodex(t)
	h.signedInCodexAccount(t, "side")

	run := launch{dir: folderWithAPathTooLongToKey(t)}.hat(t, h, "side", "resume")

	if run.code != fakecodex.ExitCode || len(run.codexCalls) != 1 {
		t.Fatalf("exit %d, calls %+v; stderr %s", run.code, run.codexCalls, run.stderr)
	}
	checkCodexStartedAs(t, h, run.codexCalls[0], "side", []string{"cli_auth_credentials_store"}, "resume")
	wantNote := "hat: note: this folder's path is too long for hat to work out where Claude keeps its memory, so this Codex session starts without the shared memory.\n"
	if run.stderr != wantNote {
		t.Errorf("stderr = %q, want %q", run.stderr, wantNote)
	}
}

func TestArgumentsTooLongForAnyHandOffAreRefusedInPlainWords(t *testing.T) {
	h := harnessWithCodex(t)
	installStandInClaude(t, h)
	work := h.created(t, "work")
	if err := h.app.prepare(work); err != nil {
		t.Fatal(err)
	}
	mustWrite(t, work.SignInFile(), "{}")
	h.signedInCodexAccount(t, "side")
	t.Setenv("PATH", h.bin)
	// Past what Windows carries on a whole line and Linux in one argument.
	tooLong := strings.Repeat("x", 200_000)

	for name, tool := range map[string]string{"work": "Claude", "side": "Codex"} {
		h.err.Reset()

		code := h.app.Run([]string{name, tooLong})

		want := "hat: your arguments are too long for a command line, so hat can't start " + tool + " with them. Put the long text in a file and name the file in your arguments instead.\n"
		if code != exitBadArgs || h.err.String() != want {
			t.Errorf("%s: exit %d, printed %q, want %q", name, code, h.err, want)
		}
	}
}

func TestAMissingCodexCreatesNothing(t *testing.T) {
	h := newHarness(t)
	t.Setenv("PATH", h.bin)
	h.app.CanAsk, h.app.In = true, strings.NewReader("codex\n")

	code := h.app.Run([]string{"side"})

	said := h.err.String()
	if code != exitFailed || !strings.Contains(said, "hat: couldn't find Codex (") || !strings.HasSuffix(said, "Install it with npm install -g @openai/codex, then run hat again. Nothing was created.\n") {
		t.Errorf("exit %d, printed %q", code, said)
	}
	if h.exists(t, "side") {
		t.Error("hat made the folder before it knew Codex was there")
	}
}

func TestAToolsNameIsNotAnAccountUnlessAFolderAlreadyHasIt(t *testing.T) {
	h := harnessWithCodex(t)
	installStandInClaude(t, h)
	h.app.CanAsk, h.app.In = true, strings.NewReader("codex\n")

	wants := map[string][]string{
		`hat: "codex" is a tool, not an account. An account's name alone starts its tool: run hat work.` + "\n":                                   {"codex", "work"},
		`hat: "claude" is a tool, not an account. An account's name alone starts its tool: run hat and the account's name, like hat work.` + "\n": {"claude", "--resume"},
	}
	for want, args := range wants {
		h.err.Reset()
		if code := h.app.Run(args); code != exitBadArgs || h.err.String() != want {
			t.Errorf("%v: exit %d, printed %q, want %q", args, code, h.err, want)
		}
	}
	if h.exists(t, "codex") || h.exists(t, "claude") {
		t.Error("hat made an account named for a tool")
	}

	named := h.created(t, "codex")
	if err := h.app.prepare(named); err != nil {
		t.Fatal(err)
	}
	mustWrite(t, named.SignInFile(), "{}")
	if run := launchHat(t, h, nil, "codex", "--resume"); run.code != claudeExitCode || len(run.calls) != 1 || run.calls[0].ConfigDir != named.Dir {
		t.Errorf("an account that already has the name didn't start: exit %d, calls %+v, stderr %s", run.code, run.calls, run.stderr)
	}
}

func TestACodexFolderHatDidNotMakeIsLeftAloneWithHowToStartIt(t *testing.T) {
	h := harnessWithCodex(t)
	theirs := h.codex.Home.AccountDir("theirs")
	mustWrite(t, filepath.Join(theirs, "installation_id"), "made-up-id")

	code := h.app.Run([]string{"theirs"})

	start := "CODEX_HOME=" + theirs + " codex"
	if runtime.GOOS == "windows" {
		start = "$env:CODEX_HOME='" + theirs + "'; codex"
	}
	if want := "hat: " + theirs + " wasn't made by hat, so hat leaves it alone. Start it with " + start + ".\n"; code != exitBadArgs || h.err.String() != want {
		t.Errorf("exit %d, printed %q, want %q", code, h.err, want)
	}
	if entries, err := os.ReadDir(theirs); err != nil || len(entries) != 1 {
		t.Errorf("hat wrote in a folder it didn't make: %v, %v", entries, err)
	}
}

func TestANameWithAClaudeAndACodexAccountStartsNeither(t *testing.T) {
	h := harnessWithCodex(t)
	work := h.created(t, "work")
	side, err := h.app.Accounts.Create(mustName(t, "work"), h.codex)
	if err != nil {
		t.Fatal(err)
	}

	code := h.app.Run([]string{"work"})

	// The example is the Claude folder: Codex keeps sessions in its own.
	want := "hat: work is two accounts: Claude in " + work.Dir + " and Codex in " + side.Dir + ". A name can start only one. Rename one folder, for example " + work.Dir + " to " + work.Dir + "2, then run hat work and hat work2.\n"
	if code != exitBadArgs || h.err.String() != want {
		t.Errorf("exit %d, printed %q, want %q", code, h.err, want)
	}
}

func TestCodexSaysToRunPlainCodexOnceWhenItsMainFolderIsFresh(t *testing.T) {
	h := newHarness(t)
	installStandInCodex(t, h)

	run := launch{answer: "codex\n"}.hat(t, h, "side")

	if want := "hat: warning: run plain codex once first, so the shared folders exist in " + h.codex.Home.Main + ". Otherwise side keeps its own copies instead of sharing main's.\n"; !strings.HasSuffix(run.stderr, want) || run.code != fakecodex.ExitCode {
		t.Errorf("exit %d, stderr %q, want it to end %q", run.code, run.stderr, want)
	}
}

func TestACodexStartDoesNotHideThatPlainClaudeHasNeverRun(t *testing.T) {
	h := newHarness(t)
	installStandInClaude(t, h)
	installStandInCodex(t, h)
	if err := errors.Join(os.RemoveAll(h.claude.Home.Main), os.Remove(h.claude.Home.MainStateFile)); err != nil {
		t.Fatal(err)
	}
	warning := "hat: warning: run plain claude once first, so the shared folders exist in " + h.claude.Home.Main + ". Otherwise work keeps its own copies instead of sharing main's.\n"

	before := launchHat(t, h, nil, "work")
	launch{answer: "codex\n"}.hat(t, h, "side")
	after := launchHat(t, h, nil, "work")

	if _, err := os.Stat(filepath.Join(h.claude.Home.Main, "projects")); err != nil {
		t.Fatalf("the Codex start left no notes folder under Claude's projects, so this proves nothing: %v", err)
	}
	if !strings.Contains(before.stderr, warning) || !strings.Contains(after.stderr, warning) {
		t.Errorf("before the Codex start hat said %q and after it %q, want the warning both times", before.stderr, after.stderr)
	}
}

func TestRemovingACodexAccountAsksFirst(t *testing.T) {
	h := harnessWithCodex(t)
	side := h.signedInCodexAccount(t, "side")
	mustWrite(t, filepath.Join(side.Dir, "sessions", "2026", "rollout.jsonl"), "a session only side can open")
	warning := "Deleting side also deletes its Codex sessions and history, which no other account can open.\nDelete side? [y/N] "

	for _, answer := range []string{"n\n", "\n", "", "codex\n"} {
		h.err.Reset()
		h.app.CanAsk, h.app.In = true, strings.NewReader(answer)

		code := h.app.Run([]string{"rm", "side"})

		if code != exitFailed || h.err.String() != warning+"Nothing was deleted.\n" {
			t.Errorf("answer %q: exit %d, printed %q", answer, code, h.err)
		}
		if _, err := os.Stat(filepath.Join(side.Dir, "sessions", "2026", "rollout.jsonl")); err != nil {
			t.Fatalf("answer %q deleted the account: %v", answer, err)
		}
	}

	h.err.Reset()
	h.app.CanAsk, h.app.In = true, strings.NewReader("y\n")

	code := h.app.Run([]string{"rm", "side"})

	wantSaid := "Removed side: its Codex sign-in, sessions, and history.\n" +
		"Shared Codex settings, instructions, and skills are untouched in " + h.codex.Home.Main + ". Shared memory is untouched in " + h.app.Memory.ProjectsDir + ".\n"
	if code != exitOK || h.err.String() != warning || h.out.String() != wantSaid {
		t.Errorf("exit %d, asked %q, said %q, want %q", code, h.err, h.out, wantSaid)
	}
	if _, err := os.Stat(side.Dir); !os.IsNotExist(err) {
		t.Error("the account folder still exists")
	}
	if data, err := os.ReadFile(filepath.Join(h.codex.Home.Main, "config.toml")); err != nil || string(data) != "model = \"shared\"\n" {
		t.Errorf("plain codex's settings were damaged: %q %v", data, err)
	}
}

func TestRemovingACodexAccountWithoutATerminalIsRefused(t *testing.T) {
	h := harnessWithCodex(t)
	side := h.signedInCodexAccount(t, "side")

	code := h.app.Run([]string{"rm", "side"})

	want := "hat: deleting side also deletes its Codex sessions and history, which no other account can open, so hat asks first. Run hat rm side in a terminal, where you can answer.\n"
	if code != exitBadArgs || h.err.String() != want {
		t.Errorf("exit %d, printed %q, want %q", code, h.err, want)
	}
	if _, err := os.Stat(side.SignInFile()); err != nil {
		t.Errorf("the account was deleted with nobody to ask: %v", err)
	}
}

func TestRemovingAClaudeAccountSaysWhatItAlwaysSaid(t *testing.T) {
	h := newHarness(t)
	if err := h.app.prepare(h.created(t, "work")); err != nil {
		t.Fatal(err)
	}

	code := h.app.Run([]string{"rm", "work"})

	want := "Removed work: its sign-in, connector sign-ins, saved browser logins, and recorded usage.\n" +
		"Shared memory, settings, and skills are untouched in " + h.claude.Home.Main + ".\n"
	if code != exitOK || h.out.String() != want || h.err.String() != "" {
		t.Errorf("exit %d, said %q, want %q; stderr %q", code, h.out, want, h.err)
	}
}
