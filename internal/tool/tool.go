// Package tool is the shape of what hat knows about a coding tool. Each
// tool's own package fills one in, and the rest of hat works from that table.
package tool

import (
	"errors"
	"fmt"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"github.com/yavuz-ozkan/hat/internal/memory"
	"github.com/yavuz-ozkan/hat/internal/run"
)

// ID names a tool where a person or a script picks one. Once shipped it never
// changes.
type ID string

// Tool is everything hat knows about one coding tool. The tool's own package
// builds it; no other package names a tool or branches on ID.
type Tool struct {
	ID      ID
	Name    string // "Claude": what messages call it
	Product string // "Claude Code": the program's full name, where a message is about installing or running it
	Command string // "claude": what the person types for the main account
	Home    Home

	// Shared items are linked to the main folder's. PerAccount items are never
	// shareable; the value says what each holds, for alsoShare refusals.
	Shared     []string
	PerAccount map[string]string

	// TakesAlsoShare is whether the person's alsoShare list names items in
	// this tool's main folder. The list is older than hat's second tool, so
	// it stays the first one's.
	TakesAlsoShare bool

	// OnlyHere describes work "hat rm" destroys that no other account holds,
	// so rm asks first. Empty means rm loses only sign-ins.
	OnlyHere string

	// AmbientCredentials are variables the tool signs in with ahead of the
	// account's saved sign-in. Only verified ones are listed.
	AmbientCredentials []string

	// SignInSteps run in order, attached to the terminal, on a first run. The
	// last one fails when sign-in didn't take.
	SignInSteps [][]string

	// LimitsNote is what "hat usage" says in place of plan limits. Empty for
	// a tool whose limits hat reads.
	LimitsNote string

	Says Wording

	// Locate finds a program hat can start with no shell in between.
	Locate func() (run.Program, error)

	// Inherit copies from main what can't be linked. It runs at every start,
	// so it changes nothing when nothing is new.
	Inherit func(accountDir string) error

	// Handoffs are the ways to give a session the project's memory, best
	// first. Never empty.
	Handoffs func(store memory.Store) []Handoff
}

// Wording is what hat tells the person about an account of this tool, where
// the tools differ in more than a name.
type Wording struct {
	// FirstRun is said before SignInSteps. %[1]s is the account's name.
	FirstRun string
	// SignedIn lines are said once a first sign-in took. %[1]s is the
	// account's name.
	SignedIn []string
	// Removed finishes "Removed work: " with what "hat rm" deleted.
	Removed string
	// Kept is said after Removed, about what rm left. %[1]s is the tool's
	// main folder and %[2]s the folder every tool's memory is under.
	Kept string
}

// Handoff is one way to start a session with the project's memory.
type Handoff struct {
	Args []string // go in front of the person's own arguments
	Note string   // told to the person when this offer is the one used
}

// ErrArgumentsTooLong means not even the smallest offer fits beside the
// person's own arguments.
var ErrArgumentsTooLong = errors.New("your arguments are too long for a command line")

// Choose returns the first offer program can carry together with userArgs.
// The fallback is list order, not a branch.
func Choose(program run.Program, offers []Handoff, userArgs []string) (Handoff, error) {
	for _, offer := range offers {
		if program.CanCarry(slices.Concat(offer.Args, userArgs)) == nil {
			return offer, nil
		}
	}
	return Handoff{}, ErrArgumentsTooLong
}

// Named finds the tool a person typed. Exact ID only: a prefix could be more
// than one tool, and a wrong guess creates a folder.
func Named(tools []Tool, answer string) (Tool, bool) {
	for _, t := range tools {
		if string(t.ID) == answer {
			return t, true
		}
	}
	return Tool{}, false
}

// Shareable is t.Shared plus also, refusing any name in t.PerAccount and any
// name Windows would read as a different file. A tool that doesn't take the
// alsoShare list shares only t.Shared.
func (t Tool) Shareable(also []string) ([]string, error) {
	if !t.TakesAlsoShare {
		also = nil
	}
	seen := map[string]bool{}
	var items []string
	for _, name := range t.Shared {
		seen[name] = true
		items = append(items, name)
	}
	for _, name := range also {
		if err := t.checkShareable(name); err != nil {
			return nil, err
		}
		if !seen[name] {
			seen[name] = true
			items = append(items, name)
		}
	}
	return items, nil
}

func (t Tool) checkShareable(name string) error {
	if name == "" || name == "." || name == ".." || filepath.Base(name) != name || filepath.IsAbs(name) {
		return fmt.Errorf("alsoShare entries are names of files or folders directly inside the main config folder, like \"my-skill-data\"; %q isn't one. Fix it in alsoShare", name)
	}
	// Windows drops a trailing dot or space from a name and reads "a:b" as the
	// stream b of file a, so such a name reaches a different file than it
	// spells, possibly one the check below would refuse.
	if runtime.GOOS == "windows" && (strings.HasSuffix(name, ".") || strings.HasSuffix(name, " ") || strings.Contains(name, ":")) {
		return fmt.Errorf("alsoShare lists %q, but Windows reads a name ending in a dot or space, or holding a colon, as a different file. Write the name exactly as the file or folder is named, like \"my-skill-data\"", name)
	}
	for owned, holds := range t.PerAccount {
		if filepath.Clean(name) == owned || (runtime.GOOS == "windows" && strings.EqualFold(name, owned)) {
			return fmt.Errorf("alsoShare lists %q, which holds %s for a single account, so sharing it would make every account use the same one. Remove it from alsoShare", name, holds)
		}
	}
	return nil
}
