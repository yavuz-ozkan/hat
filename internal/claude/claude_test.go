package claude

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/yavuz-ozkan/hat/internal/layout"
	"github.com/yavuz-ozkan/hat/internal/memory"
)

func testLayout(t *testing.T) layout.Layout {
	t.Helper()
	home := t.TempDir()
	return layout.ForHome(home, layout.UserDirs{Config: filepath.Join(home, "config"), Cache: filepath.Join(home, "cache")})
}

func TestUsageDirIsOutsideEveryClaudeFolder(t *testing.T) {
	l := testLayout(t)
	home := New(l).Home
	if strings.HasPrefix(l.UsageDir, home.Main) || strings.Contains(l.UsageDir, filepath.Base(home.AccountPrefix)) {
		t.Errorf("UsageDir %s is inside a Claude config folder", l.UsageDir)
	}
}

func TestShareableAddsExtrasWithoutDuplicates(t *testing.T) {
	claude := New(testLayout(t))

	items, err := claude.Shareable([]string{"my-skill-data", "skills"})
	if err != nil {
		t.Fatal(err)
	}

	count := map[string]int{}
	for _, item := range items {
		count[item]++
	}
	if count["my-skill-data"] != 1 || count["skills"] != 1 || len(items) != len(claude.Shared)+1 {
		t.Errorf("Shareable = %v", items)
	}
}

func TestShareableRefusesWhatBelongsToOneAccount(t *testing.T) {
	claude := New(testLayout(t))
	for _, name := range []string{".credentials.json", ".claude.json", ".hat", ".claude-as", "browser-profile", "browser-profile/", "", ".", "..", "../outside", "nested/file"} {
		if _, err := claude.Shareable([]string{name}); err == nil {
			t.Errorf("Shareable accepted %q", name)
		}
	}
}

func TestShareableRefusesWindowsNamesThatReachAnotherFile(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("only Windows reads these names as other files")
	}
	claude := New(testLayout(t))
	for _, name := range []string{".credentials.json.", ".credentials.json ", "browser-profile. ", ".claude.json:stream", "my-skill-data:x"} {
		if _, err := claude.Shareable([]string{name}); err == nil || !strings.Contains(err.Error(), "different file") {
			t.Errorf("Shareable(%q) = %v, want a refusal", name, err)
		}
	}
	if _, err := claude.Shareable([]string{"my.skill-data"}); err != nil {
		t.Errorf("a dot inside a name is fine: %v", err)
	}
}

// settingsArgs is what hat puts in front of the person's own arguments when
// Claude starts in launchDir, with the main account under home.
func settingsArgs(home, launchDir string) []string {
	return handoffs(MemoryHost(layout.Layout{Home: home}).StoreFor(launchDir))[0].Args
}

func TestSettingsArgsKeyByThePhysicalFolderOnUnix(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Claude keys by the folder as given on Windows")
	}
	physical, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(t.TempDir(), "through-a-link")
	if err := os.Symlink(physical, link); err != nil {
		t.Fatal(err)
	}

	args := settingsArgs("home", link)

	if len(args) != 2 || !strings.Contains(args[1], memory.Key(physical)) {
		t.Errorf("args = %v, want the key of %s", args, physical)
	}
}

func TestSettingsArgsPointAtMainMemoryFolder(t *testing.T) {
	dir := t.TempDir()
	mainDir := filepath.Join("home", ".claude")

	args := settingsArgs("home", dir)

	if len(args) != 2 || args[0] != "--settings" {
		t.Fatalf("args = %v", args)
	}
	var settings map[string]string
	if err := json.Unmarshal([]byte(args[1]), &settings); err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(mainDir, "projects", memory.Key(memory.ProjectRoot(dir)), "memory")
	if settings["autoMemoryDirectory"] != want {
		t.Errorf("autoMemoryDirectory = %q, want %q", settings["autoMemoryDirectory"], want)
	}
}

func TestSettingsArgsSkipFolderNamesClaudeWouldHash(t *testing.T) {
	long := filepath.Join(t.TempDir(), strings.Repeat("a", 220))
	if err := os.MkdirAll(long, 0o755); err != nil {
		t.Skip("filesystem refused a long folder name")
	}
	if args := settingsArgs("home", long); len(args) != 0 {
		t.Errorf("args = %v, want none for a folder name Claude would hash", args)
	}
}
