// Package claude is everything hat knows about Claude Code.
package claude

import (
	"context"
	"encoding/json"
	"path/filepath"
	"time"

	"github.com/yavuz-ozkan/hat/internal/layout"
	"github.com/yavuz-ozkan/hat/internal/memory"
	"github.com/yavuz-ozkan/hat/internal/run"
	"github.com/yavuz-ozkan/hat/internal/state"
	"github.com/yavuz-ozkan/hat/internal/tool"
)

const (
	mainDirName        = ".claude"
	credentialsFile    = ".credentials.json"
	stateFile          = ".claude.json"
	marker             = ".hat"
	markerBeforeRename = ".claude-as"
)

// New is Claude Code as hat runs it.
func New(l layout.Layout) tool.Tool {
	// The main account's state file sits beside its folder, not inside it,
	// because the main account runs with CLAUDE_CONFIG_DIR unset.
	mainStateFile := filepath.Join(l.Home, stateFile)
	// Claude writes its state file the first time its screen opens, before
	// any sign-in (Claude Code 2.1.357), and hat never does. The projects
	// folder comes with the first session, but hat makes it too, for a Codex
	// account's notes, so alone it proves nothing.
	firstRunLeaves := []string{mainStateFile, filepath.Join(l.Home, mainDirName, "projects")}
	return tool.Tool{
		ID:      "claude",
		Name:    "Claude",
		Product: "Claude Code",
		Command: "claude",
		Home: tool.Home{
			Main:            filepath.Join(l.Home, mainDirName),
			AccountPrefix:   filepath.Join(l.Home, mainDirName+"-"),
			EnvVar:          "CLAUDE_CONFIG_DIR",
			SignInFile:      credentialsFile,
			StateFile:       stateFile,
			ListedBy:        []string{stateFile},
			MainStateFile:   mainStateFile,
			FirstRunLeaves:  firstRunLeaves,
			Markers:         []string{marker, markerBeforeRename},
			PredecessorLink: "CLAUDE.md",
		},
		Shared: []string{
			"CLAUDE.md",
			"settings.json",
			"settings.local.json",
			"history.jsonl",
			"skills",
			"agents",
			"commands",
			"output-styles",
			"plugins",
			"projects",
			"file-history",
		},
		PerAccount: map[string]string{
			credentialsFile:    "its sign-in",
			stateFile:          "its state and connector sign-ins",
			marker:             "the hat marker",
			markerBeforeRename: "the hat marker from before hat was renamed",
			"browser-profile":  "its saved website logins",
		},
		TakesAlsoShare:     true,
		AmbientCredentials: []string{"CLAUDE_CODE_OAUTH_TOKEN", "ANTHROPIC_API_KEY", "ANTHROPIC_AUTH_TOKEN"},
		SignInSteps:        [][]string{{"auth", "login", "--claudeai"}, {"auth", "status"}},
		Says: tool.Wording{
			FirstRun: "First run for '%[1]s'. A browser window will open: sign in with the %[1]s account.",
			Removed:  "its sign-in, connector sign-ins, saved browser logins, and recorded usage",
			Kept:     "Shared memory, settings, and skills are untouched in %[1]s.",
		},
		Locate: func() (run.Program, error) { return locate(executable(l.Home)) },
		Inherit: func(accountDir string) error {
			return state.InheritFromMain(mainStateFile, filepath.Join(accountDir, stateFile))
		},
		Handoffs: handoffs,
	}
}

// MemoryHost is where every account's memory lives: the main account's
// projects folder.
func MemoryHost(l layout.Layout) memory.Host {
	return memory.Host{ProjectsDir: filepath.Join(l.Home, mainDirName, "projects")}
}

// handoffs points the account's memory straight at the main account's folder
// for the project. Every managed account reaches the shared memory through
// its projects link, and Claude asks before every write that passes through a
// link into its own settings area. Its autoMemoryDirectory setting sends
// memory writes to a named folder instead, and writes to that folder need no
// approval. Where hat can't work out the folder, Claude starts without the
// setting.
func handoffs(store memory.Store) []tool.Handoff {
	dir, ok := store.Dir()
	if !ok {
		return []tool.Handoff{{}}
	}
	settings, _ := json.Marshal(map[string]string{"autoMemoryDirectory": dir})
	return []tool.Handoff{{Args: []string{"--settings", string(settings)}}}
}

// RenewSignIn gets Claude to renew an expired sign-in itself, by running the
// cheapest command that has to call Anthropic with it: listing connectors
// fetches the account's claude.ai connectors. `claude auth status` doesn't
// work for this; it answers from the file without renewing (Claude Code
// 2.1.329). Renewing outside Claude would race any open window of the account
// over the same refresh token, and the loser is signed out.
//
// It runs in the account's own folder: `mcp list` also health-checks the
// current folder's project connectors, which renewal has no business starting.
func RenewSignIn(program run.Program, env []string, accountDir string) {
	ctx, cancel := context.WithTimeout(context.Background(), renewTimeout)
	defer cancel()
	cmd := program.Command(ctx, "mcp", "list")
	cmd.Env = env
	cmd.Dir = accountDir
	_ = cmd.Run()
}

const renewTimeout = 45 * time.Second
