package cli

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"

	"github.com/yavuz-ozkan/hat/internal/account"
	"github.com/yavuz-ozkan/hat/internal/config"
	"github.com/yavuz-ozkan/hat/internal/layout"
	"github.com/yavuz-ozkan/hat/internal/memory"
	"github.com/yavuz-ozkan/hat/internal/run"
	"github.com/yavuz-ozkan/hat/internal/share"
	"github.com/yavuz-ozkan/hat/internal/state"
	"github.com/yavuz-ozkan/hat/internal/terminal"
	"github.com/yavuz-ozkan/hat/internal/tool"
	"github.com/yavuz-ozkan/hat/internal/upgrade"
	"github.com/yavuz-ozkan/hat/internal/usage"
)

const (
	exitOK      = 0
	exitFailed  = 1
	exitBadArgs = 2
)

const helpText = `hat runs Claude Code and Codex as several accounts side by side, with one memory.

Usage:
  hat <account> [arguments]          start that account's tool with your arguments;
                                     asks before creating a new account
  hat usage [--json]                 every account; plan limits for Claude accounts,
                                     asked of Anthropic right now (unofficial, see below)
  hat usage --recorded [--json]      the same, from what Claude's status line last saved
  hat statusline [command ...]       record plan limits for "hat usage"; set it as
                                     Claude Code's statusLine command
  hat rm <account>                   delete an account hat made
  hat upgrade                        install the newest release
  hat version                        show the installed version

Examples:
  hat work                           work is a Claude account: starts Claude Code
  hat side resume --last             side is a Codex account: starts Codex
  hat usage --json
  hat statusline ~/.claude/statusline.sh
  hat statusline sh ~/.claude/statusline.sh   the same on Windows, where a script needs sh

An account is one sign-in for one tool. You pick the tool once, when hat creates
the account. After that its name alone starts it, so "work" can't be both a
Claude account and a Codex account.

Claude accounts keep their sign-in in ~/.claude-<account> and share instructions,
settings, skills, plugins, memory, and history with plain "claude" (~/.claude).
Codex accounts keep their sign-in and their sessions in ~/.codex-<account> and
share config.toml, AGENTS.md, skills, rules, agents, and plugins with plain
"codex" (~/.codex). A Codex session can only be resumed by the account that
started it. Other ~/.claude-* and ~/.codex-* folders are shown by "usage" and
otherwise left alone.

Both tools read and add to the same notes for the project you start them in:
the ones Claude Code keeps under ~/.claude/projects.

"hat usage" is unofficial: it sends each Claude account's token to an
undocumented Anthropic endpoint that may change or stop working. When that
fails for an account, it shows what "hat statusline" recorded instead.
"hat usage --recorded" reads only what "hat statusline" recorded and sends
nothing anywhere. Neither reads or sends anything of a Codex account's.
`

type App struct {
	Layout   layout.Layout
	Accounts account.Directory
	// Memory is where every account's notes live, whatever tool it runs.
	Memory    memory.Host
	In        io.Reader
	CanAsk    bool // a person is at In and can answer a question
	Out       io.Writer
	Err       io.Writer
	Version   string
	Releases  upgrade.Source
	LiveUsage usage.Checker
	// RenewSignIn gets the tool whose limits LiveUsage reads to renew an
	// expired sign-in itself.
	RenewSignIn   func(program run.Program, env []string, accountDir string)
	InstalledPath func() (string, error)
}

func (a App) commands() map[string]func(args []string) int {
	return map[string]func([]string) int{
		"help":       a.help,
		"-h":         a.help,
		"--help":     a.help,
		"version":    a.version,
		"--version":  a.version,
		"usage":      a.usage,
		"statusline": a.statusline,
		"rm":         a.remove,
		"upgrade":    a.upgrade,
	}
}

func (a App) upgrade(args []string) int {
	if len(args) != 0 {
		return a.fail(exitBadArgs, "upgrade takes no arguments. Run hat upgrade.")
	}
	exePath, err := a.InstalledPath()
	if err != nil {
		return a.fail(exitFailed, "couldn't work out where this hat is installed (%v), so it can't replace itself. Reinstall with install.sh or install.ps1 instead.", err)
	}
	result, err := upgrade.Run(a.Releases, a.Version, exePath)
	var notRestored *upgrade.NotRestoredError
	if errors.As(err, &notRestored) {
		return a.fail(exitFailed, "%v.", err)
	}
	if err != nil {
		return a.fail(exitFailed, "%v. Your current hat (%s) is unchanged.", err, a.Version)
	}
	switch result.Outcome {
	case upgrade.AlreadyNewest:
		say(a.Out, "hat %s is the newest release.", result.To)
	case upgrade.AheadOfNewest:
		say(a.Out, "hat %s is newer than the newest release (%s), so nothing changed.", result.From, result.To)
	default:
		say(a.Out, "Upgraded hat from %s to %s.", result.From, result.To)
		say(a.Out, "%s", result.Provenance.Note())
	}
	return exitOK
}

func (a App) Run(args []string) int {
	if len(args) == 0 {
		fmt.Fprint(a.Err, helpText)
		return exitBadArgs
	}
	if run, isCommand := a.commands()[args[0]]; isCommand {
		return run(args[1:])
	}
	return a.launch(args[0], args[1:])
}

const MacOSUnsupported = "hat doesn't support macOS yet. Claude Code keeps macOS sign-ins in the Keychain, not in each account's folder, so every account would ask you to sign in again at every start. Run Claude Code with plain claude on this Mac"

// Handling is how hat treats a command line on the operating system it runs
// on.
type Handling int

const (
	RunNormally Handling = iota
	// StatusLineOnly prints the status line and records nothing. A status
	// line must always print, even where hat can't record usage.
	StatusLineOnly
	RefuseUnsupported
)

// HandlingFor is how hat treats args on the operating system goos names. On
// macOS, help and version still run, so someone can see what hat is and
// which build they have.
func HandlingFor(goos string, args []string) Handling {
	if goos != "darwin" || len(args) == 0 {
		return RunNormally
	}
	switch args[0] {
	case "help", "-h", "--help", "version", "--version":
		return RunNormally
	case "statusline":
		return StatusLineOnly
	}
	return RefuseUnsupported
}

// say prints one line, without anything a terminal would act on: account
// names come from folder names, and errors, paths, and release tags from
// outside hat.
func say(w io.Writer, format string, args ...any) {
	fmt.Fprintln(w, terminal.Printable(fmt.Sprintf(format, args...)))
}

func (a App) fail(code int, format string, args ...any) int {
	say(a.Err, "hat: "+format, args...)
	return code
}

// accountName is name as an account a person may start or delete.
func (a App) accountName(name string) (account.Name, error) {
	parsed, err := account.ParseName(name)
	if err != nil {
		return account.Name{}, err
	}
	if name == "main" {
		return account.Name{}, fmt.Errorf(`"main" is the main account, which plain %q already runs. Pick another name for a separate account`, a.Accounts.Main().Tool.Command)
	}
	if _, isCommand := a.commands()[name]; isCommand {
		return account.Name{}, fmt.Errorf("%q is a hat command, so it can't be an account name. Pick another, like %s-account", name, name)
	}
	return parsed, nil
}

func (a App) help([]string) int {
	fmt.Fprint(a.Out, helpText)
	return exitOK
}

func (a App) version([]string) int {
	fmt.Fprintln(a.Out, "hat", a.Version)
	return exitOK
}

func (a App) launch(arg string, userArgs []string) int {
	name, err := a.accountName(arg)
	if err != nil {
		return a.fail(exitBadArgs, "%v.", err)
	}
	return a.launchNamed(name, userArgs)
}

func (a App) launchNamed(name account.Name, userArgs []string) int {
	switch found := a.Accounts.Lookup(name).(type) {
	case account.Clash:
		return a.fail(exitBadArgs, "%s", twoAccounts(found))
	case account.Foreign:
		return a.leaveAlone(found.Account)
	case account.Found:
		program, err := found.Account.Tool.Locate()
		if err != nil {
			return a.fail(exitFailed, "%v.", err)
		}
		return a.start(found.Account, program, userArgs)
	default:
		// account.Free, the one case left: no folder has the name.
		return a.createThenStart(name, userArgs)
	}
}

// createThenStart is what a name no folder has leads to: a new account, once
// the person says which tool it is for.
func (a App) createThenStart(name account.Name, userArgs []string) int {
	if t, isTool := tool.Named(a.Accounts.Tools, name.String()); isTool {
		return a.fail(exitBadArgs, "%q is a tool, not an account. An account's name alone starts its tool: run hat %s.", t.ID, accountMeant(userArgs))
	}
	if !a.CanAsk {
		return a.fail(exitBadArgs, "there's no account named %s. %s To create it, run hat %s in a terminal, where you can pick %s and sign in.", name, a.yourAccounts(), name, a.eitherTool(func(t tool.Tool) string { return t.Name }))
	}
	t, picked := a.askWhichTool(name)
	if !picked {
		return exitFailed
	}
	// Before the folder, so a tool that isn't installed leaves nothing behind.
	program, err := t.Locate()
	if err != nil {
		return a.fail(exitFailed, "%v. Nothing was created.", err)
	}
	acct, err := a.Accounts.Create(name, t)
	if errors.Is(err, account.ErrTaken) {
		// An answer takes long enough for something else to have made the
		// folder meanwhile, so look again at whose it is.
		return a.launchNamed(name, userArgs)
	}
	if err != nil {
		return a.fail(exitFailed, "%v", err)
	}
	return a.start(acct, program, userArgs)
}

// accountMeant is the account someone who typed a tool's name first was
// after: the word they typed next, when it could be an account's name.
func accountMeant(userArgs []string) string {
	if len(userArgs) > 0 {
		if name, err := account.ParseName(userArgs[0]); err == nil {
			return name.String()
		}
	}
	return "and the account's name, like hat work"
}

func (a App) start(acct account.Account, program run.Program, userArgs []string) int {
	a.warnAboutAmbientCredentials(acct)
	a.warnWhenMainHasNoSharedFolders(acct)
	if err := a.prepare(acct); err != nil {
		return a.fail(exitFailed, "%v", err)
	}

	set, unset := acct.Environment()
	// agent-browser gets its own browser and saved website logins per
	// account: two Chromes can't open one profile folder at once, so
	// accounts browsing side by side would otherwise collide.
	set["AGENT_BROWSER_SESSION"] = "hat-" + acct.Name
	set["AGENT_BROWSER_PROFILE"] = filepath.Join(acct.Dir, "browser-profile")
	env := run.Env(set, unset...)
	if !acct.SignedIn() {
		say(a.Out, acct.Tool.Says.FirstRun, acct.Name)
		for _, step := range acct.Tool.SignInSteps {
			if err := program.Attached(env, step); err != nil {
				return a.fail(exitFailed, "Sign-in didn't finish (%v). Run hat %s again to retry.", err, acct.Name)
			}
		}
		for _, line := range acct.Tool.Says.SignedIn {
			say(a.Out, line, acct.Name)
		}
	}

	cwd, err := os.Getwd()
	if err != nil {
		return a.fail(exitFailed, "couldn't read the current folder: %v", err)
	}
	handoff, err := tool.Choose(program, acct.Tool.Handoffs(a.Memory.StoreFor(cwd)), userArgs)
	if err != nil {
		return a.fail(exitBadArgs, "%v, so hat can't start %s with them. Put the long text in a file and name the file in your arguments instead.", err, acct.Tool.Name)
	}
	if handoff.Note != "" {
		say(a.Err, "hat: note: %s", handoff.Note)
	}
	code, err := program.Interactive(env, append(handoff.Args, userArgs...))
	if err != nil {
		return a.fail(exitFailed, "couldn't start %s (%s): %v. Install %s, or check that %q runs on its own.", acct.Tool.Name, program.Path(), err, acct.Tool.Product, acct.Tool.Command)
	}
	return code
}

func (a App) leaveAlone(acct account.Account) int {
	return a.fail(exitBadArgs, "%s wasn't made by hat, so hat leaves it alone. Start it with %s.", acct.Dir, acct.StartHint())
}

// twoAccounts is what to do about a name hat made a folder for under two
// tools, which an older hat run side by side can do. Neither is picked for
// the person.
func twoAccounts(clash account.Clash) string {
	first, second := clash.Accounts[0], clash.Accounts[1]
	rename := easiestToRename(clash.Accounts)
	return fmt.Sprintf("%s is two accounts: %s in %s and %s in %s. A name can start only one. Rename one folder, for example %s to %s2, then run hat %s and hat %s2.",
		first.Name, first.Tool.Name, first.Dir, second.Tool.Name, second.Dir, rename.Dir, rename.Dir, first.Name, first.Name)
}

// easiestToRename is the folder to suggest renaming: one whose tool keeps no
// work only there, when there is one. A tool that does keeps sessions in the
// folder, and its record of them can hold the folder's old path.
func easiestToRename(accounts []account.Account) account.Account {
	for _, acct := range slices.Backward(accounts) {
		if acct.Tool.OnlyHere == "" {
			return acct
		}
	}
	return accounts[len(accounts)-1]
}

func (a App) warnAboutAmbientCredentials(acct account.Account) {
	for _, variable := range acct.Tool.AmbientCredentials {
		if os.Getenv(variable) != "" {
			say(a.Err, "hat: warning: %s is set, so %s uses it instead of %s's own sign-in. To use %s's sign-in, %s.", variable, acct.Tool.Product, acct.Name, acct.Name, unsetForOneRun(variable, acct.Name))
		}
	}
}

func unsetForOneRun(variable, name string) string {
	if runtime.GOOS == "windows" {
		return fmt.Sprintf("run Remove-Item Env:%s in PowerShell, which clears it in this terminal only, then hat %s", variable, name)
	}
	return fmt.Sprintf("start it with env -u %s hat %s", variable, name)
}

func (a App) warnWhenMainHasNoSharedFolders(acct account.Account) {
	home := acct.Tool.Home
	for _, left := range home.FirstRunLeaves {
		if _, err := os.Stat(left); errors.Is(err, os.ErrNotExist) {
			say(a.Err, "hat: warning: run plain %s once first, so the shared folders exist in %s. Otherwise %s keeps its own copies instead of sharing main's.", acct.Tool.Command, home.Main, acct.Name)
			return
		}
	}
}

const accountDirMode = 0o700

func (a App) prepare(acct account.Account) error {
	cfg, err := config.Load(a.Layout.ConfigFile)
	if err != nil {
		return err
	}
	items, err := acct.Tool.Shareable(cfg.AlsoShare)
	if err != nil {
		return fmt.Errorf("%s: %w", a.Layout.ConfigFile, err)
	}
	// Folders made by earlier versions are 0755. Windows ignores these mode
	// bits.
	if runtime.GOOS != "windows" {
		if err := os.Chmod(acct.Dir, accountDirMode); err != nil {
			return err
		}
	}
	if err := account.MarkManaged(acct); err != nil {
		return err
	}
	warnings, err := share.Connect(acct.Dir, acct.Tool.Home.Main, items)
	for _, warning := range warnings {
		say(a.Err, "hat: warning: %v", warning)
	}
	if err != nil {
		return err
	}
	err = acct.Tool.Inherit(acct.Dir)
	if errors.Is(err, state.ErrBusy) {
		say(a.Err, "hat: warning: %v", err)
		return nil
	}
	return err
}

func (a App) remove(args []string) int {
	if len(args) != 1 {
		return a.fail(exitBadArgs, "rm takes one account name, like: hat rm work")
	}
	name, err := a.accountName(args[0])
	if err != nil {
		return a.fail(exitBadArgs, "%v.", err)
	}
	switch found := a.Accounts.Lookup(name).(type) {
	case account.Clash:
		return a.fail(exitBadArgs, "%s", twoAccounts(found))
	case account.Foreign:
		return a.fail(exitBadArgs, "%s wasn't made by hat, so hat won't delete it. Delete it yourself if you mean to.", found.Account.Dir)
	case account.Found:
		return a.removeAccount(found.Account)
	default:
		// account.Free, the one case left: no folder has the name.
		return a.fail(exitBadArgs, "there's no account named %s (%s doesn't exist). Run hat usage --recorded to see your accounts.", name, a.Accounts.Main().Tool.Home.AccountDir(name.String()))
	}
}

func (a App) removeAccount(acct account.Account) int {
	if err := account.CheckNotLinked(acct); err != nil {
		return a.fail(exitBadArgs, "%v.", err)
	}
	if lost := acct.Tool.OnlyHere; lost != "" {
		if !a.CanAsk {
			return a.fail(exitBadArgs, "deleting %s also deletes %s, so hat asks first. Run hat rm %s in a terminal, where you can answer.", acct.Name, lost, acct.Name)
		}
		say(a.Err, "Deleting %s also deletes %s.", acct.Name, lost)
		if !a.answersYes(fmt.Sprintf("Delete %s? [y/N] ", acct.Name)) {
			say(a.Err, "Nothing was deleted.")
			return exitFailed
		}
	}
	usageFile := a.usageFile(acct)
	if err := os.Remove(usageFile); err != nil && !errors.Is(err, os.ErrNotExist) {
		return a.fail(exitFailed, "couldn't delete %s's recorded usage in %s: %v. Nothing was removed. Fix that file's permissions and run hat rm %s again.", acct.Name, usageFile, err, acct.Name)
	}
	if err := account.Remove(acct); err != nil {
		return a.fail(exitFailed, "couldn't delete all of %s: %v. Shared files are untouched. Close any %s window running as %s and run hat rm %s again.", acct.Dir, err, acct.Tool.Name, acct.Name, acct.Name)
	}
	say(a.Out, "Removed %s: %s.", acct.Name, acct.Tool.Says.Removed)
	say(a.Out, acct.Tool.Says.Kept, acct.Tool.Home.Main, a.Memory.ProjectsDir)
	return exitOK
}

// usageFile is where the plan limits acct saw are recorded.
func (a App) usageFile(acct account.Account) string {
	record, _ := acct.Tool.Home.UsageRecord(acct.Dir)
	return a.Layout.UsageFile(record)
}
