// Package memory finds the folder a project's notes live in.
//
// Claude Code files every project's memory under its main account's projects
// folder, in a folder named for the project. hat works out that name at each
// launch from the folder the tool starts in, so every account reads and adds
// to the same notes.
package memory

import (
	"path/filepath"
	"runtime"
	"strings"
	"unicode/utf16"
)

// maxKeyLength is where Claude stops using the plain folder name and appends
// a hash hat can't reproduce (Claude Code 2.1.329).
const maxKeyLength = 200

// ProjectRoot is the folder Claude files a project's memory under (Claude
// Code 2.1.330). Claude doesn't ask git: it reads files, and so does hat, so a
// folder can't steer it with git settings. The root is the nearest folder at
// or above dir that holds a .git, so every subfolder of a repo shares one
// memory. When that .git is a linked worktree's pointer file, and the
// worktree's git folder points back at it, the root moves to the main repo, so
// its worktrees share one memory too. Outside git it's dir itself.
func ProjectRoot(dir string) string {
	root, found := findGitRoot(dir)
	if !found {
		return dir
	}
	return mainRepoOf(root)
}

// Key is the project folder name Claude uses under projects/. Claude's
// pattern is a JavaScript regex without the u flag, so it replaces each
// UTF-16 code unit that isn't an ASCII letter or digit with "-", and a
// character outside the Basic Multilingual Plane, like an emoji, becomes two.
func Key(root string) string {
	var key strings.Builder
	for _, r := range filepath.FromSlash(root) {
		if isASCIILetterOrDigit(r) {
			key.WriteRune(r)
			continue
		}
		key.WriteString(strings.Repeat("-", utf16.RuneLen(r)))
	}
	return key.String()
}

func isASCIILetterOrDigit(r rune) bool {
	return 'a' <= r && r <= 'z' || 'A' <= r && r <= 'Z' || '0' <= r && r <= '9'
}

// Host is the folder Claude Code files every project's memory under. It is
// the main Claude account's, because plain "claude" runs without hat and
// looks nowhere else.
type Host struct{ ProjectsDir string }

// Store is one project's notes: MEMORY.md, the index Claude loads every
// session, and one markdown file per note.
type Store struct {
	dir string // empty when Claude hashes the key and hat can't follow
}

// StoreFor is the notes for the project launchDir belongs to. On Unix Claude
// keys by the physical folder, which is what Node's process.cwd() returns,
// while Go's Getwd returns $PWD, which can go through a symlink.
func (h Host) StoreFor(launchDir string) Store {
	if runtime.GOOS != "windows" {
		if physical, err := filepath.EvalSymlinks(launchDir); err == nil {
			launchDir = physical
		}
	}
	key := Key(ProjectRoot(launchDir))
	if len(key) > maxKeyLength {
		return Store{}
	}
	return Store{dir: filepath.Join(h.ProjectsDir, key, "memory")}
}

// Dir is the folder the notes are in. ok is false when hat can't work out
// where Claude keeps them.
func (s Store) Dir() (dir string, ok bool) {
	return s.dir, s.dir != ""
}
