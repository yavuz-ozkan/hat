package tool

import (
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/yavuz-ozkan/hat/internal/layout"
)

// testHome is a home laid out the way Claude Code's is, with hat's folders
// beside it.
func testHome(t *testing.T) (Home, layout.Layout) {
	t.Helper()
	home := t.TempDir()
	l := layout.ForHome(home, layout.UserDirs{Config: filepath.Join(home, "config"), Cache: filepath.Join(home, "cache")})
	return Home{Main: filepath.Join(home, ".claude"), AccountPrefix: filepath.Join(home, ".claude-")}, l
}

func usageFile(h Home, l layout.Layout, configDir string) (path string, listed bool) {
	record, listed := h.UsageRecord(configDir)
	return l.UsageFile(record), listed
}

func TestUsageFileIsNamedForTheConfigFolder(t *testing.T) {
	h, l := testHome(t)
	cases := map[string]string{
		"":                   "main.json",
		h.Main:               "main.json",
		h.Main + "/":         "main.json",
		h.AccountDir("work"): "claude-work.json",
	}
	for configDir, want := range cases {
		if got, listed := usageFile(h, l, configDir); !listed || got != filepath.Join(l.UsageDir, want) {
			t.Errorf("UsageFile(%q) = %s, %t, want %s in %s", configDir, got, listed, want, l.UsageDir)
		}
	}
}

func TestUsageFileIsNotListedForFoldersHatUsageNeverShows(t *testing.T) {
	h, l := testHome(t)
	for _, configDir := range []string{filepath.Join(t.TempDir(), ".claude-work"), filepath.Join(l.Home, "claude-work"), h.AccountDir("")} {
		if got, listed := usageFile(h, l, configDir); listed {
			t.Errorf("UsageFile(%q) = %s, want it not listed", configDir, got)
		}
	}
}

// Windows opens .claude-work. and ".claude-work " as .claude-work, and
// .claude-work:x as a stream of it. None of them may pick a record file of
// its own, like claude-work..json.
func TestUsageFileIsNotListedForNamesWindowsWouldRead(t *testing.T) {
	h, l := testHome(t)
	for _, name := range namesWindowsWouldRead {
		configDir := filepath.Join(l.Home, name)
		got, listed := usageFile(h, l, configDir)
		switch {
		case runtime.GOOS == "windows" && listed:
			t.Errorf("UsageFile(%q) = %s, want it not listed", configDir, got)
		case runtime.GOOS != "windows" && got != filepath.Join(l.UsageDir, name[1:]+".json"):
			t.Errorf("UsageFile(%q) = %s, %t, want the folder's own record file, since Linux keeps the name as is", configDir, got, listed)
		}
	}
}

var namesWindowsWouldRead = []string{".claude-work.", ".claude-work ", ".claude-work. .", ".claude-work:x", ".claude-work::$DATA", ".claude-a:b"}

func TestUsageFileIgnoresCaseOnWindows(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("only Windows paths are case-insensitive")
	}
	h, l := testHome(t)
	if got, _ := usageFile(h, l, strings.ToUpper(h.AccountDir("work"))); got != filepath.Join(l.UsageDir, "claude-work.json") {
		t.Errorf("UsageFile with other case = %s", got)
	}
}
