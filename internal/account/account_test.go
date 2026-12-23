package account

import (
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"testing"

	"github.com/yavuz-ozkan/hat/internal/claude"
	"github.com/yavuz-ozkan/hat/internal/layout"
	"github.com/yavuz-ozkan/hat/internal/share"
	"github.com/yavuz-ozkan/hat/internal/tool"
)

func write(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
}

func mustName(t *testing.T, text string) Name {
	t.Helper()
	name, err := ParseName(text)
	if err != nil {
		t.Fatal(err)
	}
	return name
}

// homeWithAccounts is a home where Claude Code is the one tool, holding one
// account folder of each kind.
func homeWithAccounts(t *testing.T) Directory {
	t.Helper()
	home := t.TempDir()
	l := layout.ForHome(home, layout.UserDirs{Config: filepath.Join(home, "config"), Cache: filepath.Join(home, "cache")})
	claudeCode := claude.New(l)
	dirOf := claudeCode.Home.AccountDir
	write(t, filepath.Join(claudeCode.Home.Main, "CLAUDE.md"))
	write(t, filepath.Join(dirOf("made-by-hat"), ".claude.json"))
	if err := MarkManaged(Account{Tool: claudeCode, Dir: dirOf("made-by-hat")}); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(dirOf("made-before-the-rename"), ".claude.json"))
	write(t, filepath.Join(dirOf("made-before-the-rename"), ".claude-as"))
	write(t, filepath.Join(dirOf("made-by-old-script"), ".claude.json"))
	if _, err := share.Connect(dirOf("made-by-old-script"), claudeCode.Home.Main, []string{"CLAUDE.md"}); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(dirOf("kept-separate"), ".claude.json"))
	if err := os.MkdirAll(dirOf("no-state-file"), 0o755); err != nil {
		t.Fatal(err)
	}
	return Directory{Tools: []tool.Tool{claudeCode}}
}

func TestAllOrdersMainThenManagedThenUnmanaged(t *testing.T) {
	d := homeWithAccounts(t)

	accounts, _, err := d.All()
	if err != nil {
		t.Fatal(err)
	}

	var got []string
	for _, a := range accounts {
		got = append(got, a.Name)
	}
	want := []string{"main", "made-before-the-rename", "made-by-hat", "made-by-old-script", "kept-separate"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("accounts = %v, want %v", got, want)
	}
	if accounts[0].Kind != Main || accounts[0].StateFile() != d.Tools[0].Home.MainStateFile {
		t.Errorf("main account = %+v", accounts[0])
	}
	if accounts[4].Kind != Unmanaged {
		t.Errorf("kept-separate kind = %v, want Unmanaged", accounts[4].Kind)
	}
}

func TestLookupFindsTheFoldersHatMadeAndLeavesTheRest(t *testing.T) {
	d := homeWithAccounts(t)

	for _, name := range []string{"made-by-hat", "made-before-the-rename", "made-by-old-script"} {
		if found, ok := d.Lookup(mustName(t, name)).(Found); !ok || found.Account.Kind != Managed || found.Account.Name != name {
			t.Errorf("Lookup(%q) = %#v, want it found as hat's", name, d.Lookup(mustName(t, name)))
		}
	}
	for _, name := range []string{"kept-separate", "no-state-file"} {
		if foreign, ok := d.Lookup(mustName(t, name)).(Foreign); !ok || foreign.Account.Kind != Unmanaged {
			t.Errorf("Lookup(%q) = %#v, want a folder hat didn't make", name, d.Lookup(mustName(t, name)))
		}
	}
	if _, free := d.Lookup(mustName(t, "brand-new")).(Free); !free {
		t.Errorf("Lookup of a name no folder has = %#v, want Free", d.Lookup(mustName(t, "brand-new")))
	}
}

func TestEnvironmentUnsetsConfigDirOnlyForMain(t *testing.T) {
	d := homeWithAccounts(t)

	set, unset := d.Main().Environment()
	if len(set) != 0 || !reflect.DeepEqual(unset, []string{"CLAUDE_CONFIG_DIR"}) {
		t.Errorf("main: set=%v unset=%v, want CLAUDE_CONFIG_DIR unset", set, unset)
	}

	work := Account{Name: "work", Tool: d.Tools[0], Kind: Managed, Dir: d.Tools[0].Home.AccountDir("work")}
	set, unset = work.Environment()
	if set["CLAUDE_CONFIG_DIR"] != work.Dir || len(unset) != 0 {
		t.Errorf("work: set=%v unset=%v, want CLAUDE_CONFIG_DIR=%s", set, unset, work.Dir)
	}
}

func TestParseName(t *testing.T) {
	for _, ok := range []string{"work", "client-a", "a", "2nd-team"} {
		if name, err := ParseName(ok); err != nil || name.String() != ok {
			t.Errorf("ParseName(%q) = %q, %v", ok, name, err)
		}
	}
	for _, bad := range []string{"", "Work", "-x", "a b", "../x"} {
		if _, err := ParseName(bad); err == nil {
			t.Errorf("ParseName(%q) accepted a bad name", bad)
		}
	}
}

// "hat usage" lists exactly the accounts whose usage hat statusline records,
// so no row points at a record file that can't exist.
func TestAllListsOnlyAccountsWhoseUsageIsRecorded(t *testing.T) {
	d := homeWithAccounts(t)
	odd := []string{"work.", "work "}
	if runtime.GOOS != "windows" {
		odd = append(odd, "a:b")
	}
	for _, name := range odd {
		dir := d.Tools[0].Home.AccountPrefix + name
		if runtime.GOOS == "windows" {
			dir = `\\?\` + dir
		}
		if err := os.Mkdir(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(dir+string(filepath.Separator)+".claude.json", []byte("{}"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	accounts, _, err := d.All()
	if err != nil {
		t.Fatal(err)
	}

	listed := map[string]bool{}
	for _, acct := range accounts {
		listed[acct.Name] = true
		if _, recorded := acct.Tool.Home.UsageRecord(acct.Dir); !recorded {
			t.Errorf("All lists %q, whose usage is never recorded", acct.Name)
		}
	}
	for _, name := range odd {
		if want := runtime.GOOS != "windows"; listed[name] != want {
			t.Errorf("%q listed = %t, want %t", name, listed[name], want)
		}
	}
}
