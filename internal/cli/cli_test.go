package cli

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yavuz-ozkan/hat/internal/account"
	"github.com/yavuz-ozkan/hat/internal/layout"
	"github.com/yavuz-ozkan/hat/internal/share"
	"github.com/yavuz-ozkan/hat/internal/tool"
)

type harness struct {
	app      App
	out, err *bytes.Buffer
	layout   layout.Layout
	claude   tool.Tool
	codex    tool.Tool
	// bin is the only folder on PATH when hat runs in its own process, so
	// the machine's own Claude and Codex are never the ones started.
	bin string
}

func newHarness(t *testing.T) harness {
	t.Helper()
	l := testLayout(t.TempDir())
	app := testApp(l)
	claude, codex := app.Accounts.Tools[0], app.Accounts.Tools[1]
	mustWrite(t, filepath.Join(claude.Home.Main, "projects", "repo", "memory", "MEMORY.md"), "shared memory")
	mustWrite(t, filepath.Join(claude.Home.Main, "CLAUDE.md"), "shared instructions")
	mustWrite(t, claude.Home.MainStateFile, `{"mcpServers":{"linear":{"type":"http","url":"https://mcp.linear.app/mcp"}}}`)
	out, errOut := &bytes.Buffer{}, &bytes.Buffer{}
	app.Out, app.Err, app.Version, app.LiveUsage = out, errOut, "test", nothingMayBeSent(t)
	return harness{app: app, out: out, err: errOut, layout: l, claude: claude, codex: codex, bin: t.TempDir()}
}

func mustName(t *testing.T, text string) account.Name {
	t.Helper()
	name, err := account.ParseName(text)
	if err != nil {
		t.Fatal(err)
	}
	return name
}

// created is a new account's folder, as a yes at the create question leaves
// it.
func (h harness) created(t *testing.T, name string) account.Account {
	t.Helper()
	acct, err := h.app.Accounts.Create(mustName(t, name), h.claude)
	if err != nil {
		t.Fatal(err)
	}
	return acct
}

func (h harness) madeByHat(t *testing.T, name string) bool {
	t.Helper()
	_, found := h.app.Accounts.Lookup(mustName(t, name)).(account.Found)
	return found
}

func (h harness) exists(t *testing.T, name string) bool {
	t.Helper()
	_, free := h.app.Accounts.Lookup(mustName(t, name)).(account.Free)
	return !free
}

func mustWrite(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestPrepareBuildsAManagedAccount(t *testing.T) {
	h := newHarness(t)
	acct := h.created(t, "work")

	if err := h.app.prepare(acct); err != nil {
		t.Fatal(err)
	}

	if !share.IsLinkTo(filepath.Join(acct.Dir, "projects"), filepath.Join(h.claude.Home.Main, "projects")) {
		t.Error("projects isn't linked to main")
	}
	if data, _ := os.ReadFile(acct.StateFile()); !strings.Contains(string(data), "mcp.linear.app") {
		t.Errorf("connectors not copied: %s", data)
	}
	if !h.madeByHat(t, "work") {
		t.Error("folder isn't marked managed")
	}
}

func TestPrepareLinksAlsoShareItems(t *testing.T) {
	h := newHarness(t)
	mustWrite(t, filepath.Join(h.claude.Home.Main, "my-skill-data", "board.json"), "{}")
	mustWrite(t, h.layout.ConfigFile, `{"alsoShare":["my-skill-data"]}`)
	acct := h.created(t, "work")

	if err := h.app.prepare(acct); err != nil {
		t.Fatal(err)
	}

	if !share.IsLinkTo(filepath.Join(acct.Dir, "my-skill-data"), filepath.Join(h.claude.Home.Main, "my-skill-data")) {
		t.Error("alsoShare item isn't linked")
	}
}

func TestRemoveDeletesAccountAndKeepsSharedMemory(t *testing.T) {
	h := newHarness(t)
	acct := h.created(t, "work")
	if err := h.app.prepare(acct); err != nil {
		t.Fatal(err)
	}
	mustWrite(t, acct.SignInFile(), "{}")

	code := h.app.Run([]string{"rm", "work"})

	if code != exitOK {
		t.Fatalf("exit %d: %s", code, h.err)
	}
	if _, err := os.Stat(acct.Dir); !os.IsNotExist(err) {
		t.Error("account folder still exists")
	}
	data, err := os.ReadFile(filepath.Join(h.claude.Home.Main, "projects", "repo", "memory", "MEMORY.md"))
	if err != nil || string(data) != "shared memory" {
		t.Errorf("shared memory damaged: %q %v", data, err)
	}
}

func TestRemoveDeletesTheAccountsRecordedUsage(t *testing.T) {
	h := newHarness(t)
	work := h.created(t, "work")
	if err := h.app.prepare(work); err != nil {
		t.Fatal(err)
	}
	t.Setenv("CLAUDE_CONFIG_DIR", work.Dir)
	h.runStatusLine(t, statusLineInput)
	recorded := h.app.usageFile(work)
	if _, err := os.Stat(recorded); err != nil {
		t.Fatalf("nothing recorded to remove: %v", err)
	}

	code := h.app.Run([]string{"rm", "work"})

	if _, err := os.Stat(recorded); code != exitOK || !os.IsNotExist(err) {
		t.Errorf("exit %d, recorded usage still at %s: %v", code, recorded, err)
	}
}

func TestRemoveThatCantFinishCanBeRunAgain(t *testing.T) {
	h := newHarness(t)
	work := h.created(t, "work")
	if err := h.app.prepare(work); err != nil {
		t.Fatal(err)
	}
	mustWrite(t, work.SignInFile(), "{}")
	release := makeUndeletable(t, filepath.Join(work.Dir, "session-env"))

	code := h.app.Run([]string{"rm", "work"})

	if code != exitFailed || !strings.Contains(h.err.String(), "run hat rm work again") {
		t.Fatalf("exit %d, stderr %q", code, h.err)
	}
	if !h.madeByHat(t, "work") {
		t.Fatal("the half-deleted folder no longer counts as hat's, so rm can't be retried")
	}
	release()
	h.err.Reset()
	if code := h.app.Run([]string{"rm", "work"}); code != exitOK {
		t.Errorf("second rm: exit %d, stderr %q", code, h.err)
	}
	if _, err := os.Stat(work.Dir); !os.IsNotExist(err) {
		t.Error("account folder still exists after the second rm")
	}
}

func TestRemoveRefusesFoldersClaudeAsDidNotMake(t *testing.T) {
	h := newHarness(t)
	personal := h.claude.Home.AccountDir("personal")
	mustWrite(t, filepath.Join(personal, ".claude.json"), "{}")

	code := h.app.Run([]string{"rm", "personal"})

	if code != exitBadArgs || !strings.Contains(h.err.String(), "wasn't made by hat") {
		t.Errorf("exit %d, stderr %q", code, h.err)
	}
	if _, err := os.Stat(personal); err != nil {
		t.Error("unmanaged folder was touched")
	}
}

func TestLaunchRefusesFoldersClaudeAsDidNotMake(t *testing.T) {
	h := newHarness(t)
	mustWrite(t, filepath.Join(h.claude.Home.AccountDir("personal"), ".claude.json"), "{}")

	code := h.app.Run([]string{"personal"})

	if code != exitBadArgs || !strings.Contains(h.err.String(), "leaves it alone") {
		t.Errorf("exit %d, stderr %q", code, h.err)
	}
}

func TestBadArgumentsExplainTheFix(t *testing.T) {
	cases := map[string][]string{
		"isn't a usable account name": {"Bad Name"},
		"rm takes one account name":   {"rm"},
		"there's no account named":    {"rm", "ghost"},
		"usage doesn't take":          {"usage", "--yaml"},
	}
	for want, args := range cases {
		h := newHarness(t)
		if code := h.app.Run(args); code != exitBadArgs || !strings.Contains(h.err.String(), want) {
			t.Errorf("%v: exit %d, stderr %q, want %q", args, code, h.err, want)
		}
	}
}

func TestHelpSaysHowAccountsOfBothToolsStart(t *testing.T) {
	h := newHarness(t)

	code := h.app.Run([]string{"help"})

	wants := []string{
		"hat runs Claude Code and Codex as several accounts side by side, with one memory.\n\nUsage:\n  hat <account> [arguments]          start that account's tool with your arguments;\n",
		"  hat work                           work is a Claude account: starts Claude Code\n  hat side resume --last             side is a Codex account: starts Codex\n  hat usage --json\n  hat statusline ~/.claude/statusline.sh\n  hat statusline sh ~/.claude/statusline.sh   the same on Windows, where a script needs sh\n",
		"  hat statusline [command ...]       record plan limits for \"hat usage\"; set it as\n                                     Claude Code's statusLine command\n",
		"  hat upgrade                        install the newest release\n  hat version                        show the installed version\n",
		"Other ~/.claude-* and ~/.codex-* folders are shown by \"usage\" and\notherwise left alone.\n",
		"An account is one sign-in for one tool. You pick the tool once, when hat creates\nthe account.",
		"A Codex session can only be resumed by the account that\nstarted it.",
		"the ones Claude Code keeps under ~/.claude/projects.\n",
		"\"hat usage\" is unofficial",
	}
	for _, want := range wants {
		if code != exitOK || !strings.Contains(h.out.String(), want) {
			t.Errorf("exit %d, help is missing %q", code, want)
		}
	}
}

func TestCommandNameIsRefusedAsAccountName(t *testing.T) {
	h := newHarness(t)

	code := h.app.Run([]string{"rm", "usage"})

	if code != exitBadArgs || !strings.Contains(h.err.String(), "is a hat command") || !strings.Contains(h.err.String(), "usage-account") {
		t.Errorf("exit %d, stderr %q", code, h.err)
	}
}

func TestUpgradeSaysSoWhenItCantFindItself(t *testing.T) {
	h := newHarness(t)
	h.app.InstalledPath = func() (string, error) { return "", errors.New("executable path unavailable") }

	code := h.app.Run([]string{"upgrade"})

	if code != exitFailed || !strings.Contains(h.err.String(), "couldn't work out where this hat is installed (executable path unavailable)") {
		t.Errorf("exit %d, stderr %q", code, h.err)
	}
}

func TestMainIsRefusedAsAccountName(t *testing.T) {
	h := newHarness(t)

	code := h.app.Run([]string{"main"})

	if code != exitBadArgs || !strings.Contains(h.err.String(), `plain "claude"`) {
		t.Errorf("exit %d, stderr %q", code, h.err)
	}
	if _, err := os.Stat(h.claude.Home.AccountDir("main")); !os.IsNotExist(err) {
		t.Error("created a folder for main")
	}
}

func TestRemoveRefusesAnAccountFolderThatIsALink(t *testing.T) {
	h := newHarness(t)
	moved := filepath.Join(t.TempDir(), "work-moved")
	if err := os.Mkdir(moved, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := h.app.prepare(account.Account{Name: "work", Tool: h.claude, Kind: account.Managed, Dir: moved}); err != nil {
		t.Fatal(err)
	}
	mustWrite(t, filepath.Join(moved, "session-notes.md"), "the account's own files")
	if err := os.Symlink(moved, h.claude.Home.AccountDir("work")); err != nil {
		t.Skipf("can't create a folder link here: %v", err)
	}

	code := h.app.Run([]string{"rm", "work"})

	if code != exitBadArgs || !strings.Contains(h.err.String(), "won't delete through it") {
		t.Errorf("exit %d, stderr %q", code, h.err)
	}
	if got, err := os.ReadFile(filepath.Join(moved, "session-notes.md")); err != nil || string(got) != "the account's own files" {
		t.Errorf("deleted through the link: %q %v", got, err)
	}
}

func TestMacOSRunsHelpVersionAndAStatusLineThatRecordsNothing(t *testing.T) {
	cases := map[Handling][][]string{
		RunNormally:       {{}, {"help"}, {"-h"}, {"--help"}, {"version"}, {"--version"}},
		StatusLineOnly:    {{"statusline"}, {"statusline", "sh", "~/.claude/statusline.sh"}},
		RefuseUnsupported: {{"work"}, {"usage"}, {"usage", "--recorded"}, {"rm", "work"}, {"upgrade"}, {"work", "--help"}},
	}
	for want, commandLines := range cases {
		for _, args := range commandLines {
			if got := HandlingFor("darwin", args); got != want {
				t.Errorf("darwin %v: HandlingFor = %d, want %d", args, got, want)
			}
		}
	}
	for _, goos := range []string{"windows", "linux"} {
		for _, args := range [][]string{{"work"}, {"statusline"}, {"usage"}} {
			if got := HandlingFor(goos, args); got != RunNormally {
				t.Errorf("%s %v: HandlingFor = %d, want it to run normally", goos, args, got)
			}
		}
	}
	if !strings.Contains(MacOSUnsupported, "doesn't support macOS") || !strings.Contains(MacOSUnsupported, "Keychain") {
		t.Errorf("MacOSUnsupported = %q", MacOSUnsupported)
	}
}
