// Package codex is everything hat knows about Codex.
package codex

import (
	"bytes"
	"encoding/json"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/yavuz-ozkan/hat/internal/layout"
	"github.com/yavuz-ozkan/hat/internal/memory"
	"github.com/yavuz-ozkan/hat/internal/tool"
)

const (
	id          = "codex"
	mainDirName = ".codex"
	signInFile  = "auth.json"
	marker      = ".hat"
	// installationID is a file Codex writes in a home the first time its
	// screen opens there, before anyone signs in (Codex 0.179.0).
	installationID = "installation_id"
)

// New is Codex as hat runs it.
func New(l layout.Layout) tool.Tool {
	return tool.Tool{
		ID:      id,
		Name:    "Codex",
		Product: "Codex",
		Command: "codex",
		Home: tool.Home{
			Main:          filepath.Join(l.Home, mainDirName),
			AccountPrefix: filepath.Join(l.Home, mainDirName+"-"),
			EnvVar:        "CODEX_HOME",
			SignInFile:    signInFile,
			// Codex leaves nothing behind until its screen has opened, so an
			// account that hasn't got that far is listed by hat's own marker.
			ListedBy: []string{marker, installationID},
			// Codex unpacks its built-in skills here the first time it starts
			// (Codex 0.179.0).
			FirstRunLeaves: []string{filepath.Join(l.Home, mainDirName, "skills")},
			Markers:        []string{marker},
		},
		Shared: []string{
			"config.toml",
			"AGENTS.md",
			"skills",
			"rules",
			"agents",
			"plugins",
		},
		// The session databases are per account too. Their names carry a
		// version number (state_5.sqlite), so they aren't listed.
		PerAccount: map[string]string{
			signInFile:        "its sign-in",
			"sessions":        "its sessions",
			"history.jsonl":   "its history",
			"memories":        "Codex's own memories",
			installationID:    "the id Codex gave this folder",
			marker:            "the hat marker",
			"browser-profile": "its saved website logins",
		},
		OnlyHere:    "its Codex sessions and history, which no other account can open",
		SignInSteps: [][]string{withSignInStore("login"), withSignInStore("login", "status")},
		LimitsNote:  "hat doesn't show Codex plan limits yet.",
		Says: tool.Wording{
			FirstRun: "First run for '%[1]s'. Codex will open a browser window: sign in with the account %[1]s should use.",
			SignedIn: []string{
				"%[1]s shares settings, instructions, and skills with plain codex, and this project's memory with Claude.",
				"Its sessions are its own: only %[1]s can resume a session %[1]s started.",
			},
			Removed: "its Codex sign-in, sessions, and history",
			Kept:    "Shared Codex settings, instructions, and skills are untouched in %[1]s. Shared memory is untouched in %[2]s.",
		},
		Locate: locate,
		// Connectors and project trust travel in the linked config.toml, so
		// there is nothing to copy.
		Inherit:  func(string) error { return nil },
		Handoffs: handoffs,
	}
}

// signInStore keeps the sign-in in the account's folder even when the linked
// config.toml says to use the system keyring, which every account would
// share.
var signInStore = []string{"-c", `cli_auth_credentials_store="file"`}

func withSignInStore(args ...string) []string {
	return slices.Concat(signInStore, args)
}

// handoffs gives Codex the notes as instructions and the right to write
// them. Codex has no setting that points its memory at a folder, so the index
// travels on the command line, and when it's too long for one, Codex is told
// where to read it.
func handoffs(store memory.Store) []tool.Handoff {
	briefing, err := store.OpenForGuest(id)
	if err != nil {
		return []tool.Handoff{{
			Args: signInStore,
			Note: fmt.Sprintf("%v, so this Codex session starts without the shared memory.", err),
		}}
	}
	// A setting, not --add-dir: in a folder it doesn't trust yet Codex is
	// read-only, and there it refuses to start with --add-dir.
	grant := []string{"-c", "sandbox_workspace_write.writable_roots=[" + tomlString(briefing.Dir) + "]"}
	return []tool.Handoff{
		{Args: slices.Concat(signInStore, developerInstructions(briefing.WithIndex()), grant)},
		{
			Args: slices.Concat(signInStore, developerInstructions(briefing.PointingAtIndex()), grant),
			Note: fmt.Sprintf("this project's memory index is %d KB, too long to hand to Codex on a command line, so Codex was told where it is and reads it itself, which costs it a few extra steps per question. Trimming MEMORY.md in %s brings it back.",
				(briefing.IndexSize()+512)/1024, briefing.Dir),
		},
	}
}

func developerInstructions(text string) []string {
	return []string{"-c", "developer_instructions=" + tomlString(text)}
}

// tomlString writes text as a TOML basic string. Not TOML's literal string
// form, which has no escapes: an index holding the quotes that close it
// would end it, and the rest would be read as configuration.
// A JSON string is a TOML basic string once DEL is escaped, which JSON
// allows bare and TOML doesn't. Codex takes a value it can't parse as TOML
// literally, quotes and all, so one bare DEL would hand it the escaped text.
func tomlString(text string) string {
	var encoded bytes.Buffer
	encoder := json.NewEncoder(&encoded)
	// Otherwise &, < and > become \u0026 and so on: valid, but three times
	// the length on a line that has a limit.
	encoder.SetEscapeHTML(false)
	_ = encoder.Encode(text)
	return strings.ReplaceAll(strings.TrimSuffix(encoded.String(), "\n"), "\x7f", `\u007f`)
}
