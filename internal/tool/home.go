package tool

import (
	"path/filepath"
	"runtime"
	"strings"
)

// Home is where a tool keeps accounts.
type Home struct {
	Main          string // ~/.claude, absolute
	AccountPrefix string // ~/.claude-, absolute. Also the record of which tool an account is.
	EnvVar        string // CLAUDE_CONFIG_DIR: names the account folder a start uses
	SignInFile    string // inside an account folder; its presence means signed in
	// StateFile is where the tool keeps an account's state, inside its folder.
	// Empty for a tool whose state hat doesn't read.
	StateFile string
	// ListedBy are files inside an account folder. A folder holding none of
	// them isn't listed as an account: the tool has never started there.
	ListedBy []string
	// MainStateFile is the main account's, absolute, for a tool that keeps it
	// outside Main.
	MainStateFile string
	// FirstRunLeaves are files and folders, absolute, that all exist once the
	// plain tool has run. hat never creates at least one of them. Linking
	// before then makes private copies, so hat warns.
	FirstRunLeaves []string
	// Markers are the files that mark a folder as made by hat. hat writes the
	// first; the rest are what earlier versions left.
	Markers []string
	// PredecessorLink is an item whose link to Main marks a folder made by
	// hat's predecessor script. Empty for a tool with no predecessor.
	PredecessorLink string
}

func (h Home) AccountDir(name string) string {
	return h.AccountPrefix + name
}

// UsageRecord names the record of the plan limits seen by the account in
// dir, for the folders "hat usage" lists: Main and each folder under
// AccountPrefix. For any other folder listed is false and nothing is
// recorded, since nothing would ever show it. An empty dir means Main,
// matching how the tool treats its variable when it's unset.
func (h Home) UsageRecord(dir string) (record string, listed bool) {
	if dir == "" {
		dir = h.Main
	}
	dir = filepath.Clean(dir)
	base := foldCase(filepath.Base(dir))
	prefix := foldCase(filepath.Base(h.AccountPrefix))
	switch {
	case samePath(dir, h.Main):
		return "main", true
	case samePath(filepath.Dir(dir), filepath.Dir(h.AccountPrefix)) && strings.HasPrefix(base, prefix) && base != prefix && isPlainName(base):
		return strings.TrimPrefix(base, "."), true
	default:
		return "", false
	}
}

// isPlainName is whether the system opens the folder by exactly this name.
// Windows drops trailing dots and spaces, so ".claude-work." is .claude-work,
// and a colon names a stream inside a file, so neither may pick a record file
// there. On Linux they're ordinary, distinct folder names.
func isPlainName(name string) bool {
	if runtime.GOOS != "windows" {
		return true
	}
	return !strings.Contains(name, ":") && strings.TrimRight(name, ". ") == name
}

func samePath(a, b string) bool {
	return foldCase(filepath.Clean(a)) == foldCase(filepath.Clean(b))
}

// foldCase lowers paths on Windows, where C:\Users\Me and c:\users\me name the
// same folder.
func foldCase(path string) string {
	if runtime.GOOS == "windows" {
		return strings.ToLower(path)
	}
	return path
}
