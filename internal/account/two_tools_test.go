package account

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/yavuz-ozkan/hat/internal/tool"
)

// madeUpTool keeps accounts in ~/.<id>-<name>, with nothing of any real tool
// in it.
func madeUpTool(home string, id tool.ID) tool.Tool {
	return tool.Tool{
		ID: id,
		Home: tool.Home{
			Main:          filepath.Join(home, "."+string(id)),
			AccountPrefix: filepath.Join(home, "."+string(id)+"-"),
			StateFile:     "state.json",
			ListedBy:      []string{"state.json"},
			Markers:       []string{".hat"},
		},
	}
}

// twoTools is a home two tools keep accounts in, first before second.
func twoTools(t *testing.T) (d Directory, first, second tool.Tool) {
	t.Helper()
	home := t.TempDir()
	first, second = madeUpTool(home, "first"), madeUpTool(home, "second")
	return Directory{Tools: []tool.Tool{first, second}}, first, second
}

func folderHatDidNotMake(t *testing.T, owner tool.Tool, name string) {
	t.Helper()
	write(t, filepath.Join(owner.Home.AccountDir(name), owner.Home.StateFile))
}

func mustCreate(t *testing.T, d Directory, owner tool.Tool, name string) Account {
	t.Helper()
	acct, err := d.Create(mustName(t, name), owner)
	if err != nil {
		t.Fatal(err)
	}
	return acct
}

func TestLookupFindsAnAccountUnderWhicheverToolHoldsIt(t *testing.T) {
	d, _, second := twoTools(t)
	mustCreate(t, d, second, "side")

	found, ok := d.Lookup(mustName(t, "side")).(Found)

	if !ok || found.Account.Tool.ID != second.ID || found.Account.Dir != second.Home.AccountDir("side") {
		t.Errorf("Lookup = %#v, want the second tool's account", found)
	}
}

func TestLookupPrefersTheFolderHatMadeOverOneItDidNot(t *testing.T) {
	d, first, second := twoTools(t)
	folderHatDidNotMake(t, first, "work")
	mustCreate(t, d, second, "work")

	found, ok := d.Lookup(mustName(t, "work")).(Found)

	if !ok || found.Account.Tool.ID != second.ID {
		t.Errorf("Lookup = %#v, want the account hat made, though the other tool is listed first", d.Lookup(mustName(t, "work")))
	}
}

func TestLookupCallsANameOnlyFoldersHatDidNotMakeHaveForeign(t *testing.T) {
	d, _, second := twoTools(t)
	folderHatDidNotMake(t, second, "theirs")

	foreign, ok := d.Lookup(mustName(t, "theirs")).(Foreign)

	if !ok || foreign.Account.Tool.ID != second.ID || foreign.Account.Kind != Unmanaged {
		t.Errorf("Lookup = %#v, want Foreign under the second tool", d.Lookup(mustName(t, "theirs")))
	}
}

func TestLookupReportsANameHatMadeUnderTwoToolsAsAClash(t *testing.T) {
	d, first, second := twoTools(t)
	mustCreate(t, d, first, "work")
	mustCreate(t, d, second, "work")

	clash, ok := d.Lookup(mustName(t, "work")).(Clash)

	if !ok || len(clash.Accounts) != 2 || clash.Accounts[0].Tool.ID != first.ID || clash.Accounts[1].Tool.ID != second.ID {
		t.Errorf("Lookup = %#v, want a clash naming both accounts in tool order", d.Lookup(mustName(t, "work")))
	}
}

func TestCreateLeavesAMarkedFolderAndNothingElse(t *testing.T) {
	d, first, _ := twoTools(t)

	acct := mustCreate(t, d, first, "work")

	if acct.Kind != Managed || acct.Name != "work" || acct.Dir != first.Home.AccountDir("work") {
		t.Errorf("Create = %+v", acct)
	}
	if _, ok := d.Lookup(mustName(t, "work")).(Found); !ok {
		t.Errorf("Lookup after Create = %#v, want it found as hat's", d.Lookup(mustName(t, "work")))
	}
	if got := namesIn(t, acct.Dir); !reflect.DeepEqual(got, []string{".hat"}) {
		t.Errorf("the new folder holds %v, want only the marker", got)
	}
	if got := namesIn(t, filepath.Dir(acct.Dir)); !reflect.DeepEqual(got, []string{".first-work"}) {
		t.Errorf("home holds %v, want only the account folder", got)
	}
}

func TestCreateRefusesANameWhoseFolderAlreadyExists(t *testing.T) {
	d, first, _ := twoTools(t)
	empty, inUse := first.Home.AccountDir("empty"), first.Home.AccountDir("in-use")
	if err := os.Mkdir(empty, 0o755); err != nil {
		t.Fatal(err)
	}
	folderHatDidNotMake(t, first, "in-use")

	for _, name := range []string{"empty", "in-use"} {
		if _, err := d.Create(mustName(t, name), first); !errors.Is(err, ErrTaken) {
			t.Errorf("Create(%q) = %v, want ErrTaken", name, err)
		}
	}

	if got := namesIn(t, empty); len(got) != 0 {
		t.Errorf("hat wrote %v in a folder it didn't make", got)
	}
	if got := namesIn(t, inUse); !reflect.DeepEqual(got, []string{"state.json"}) {
		t.Errorf("the folder hat didn't make now holds %v", got)
	}
	if got := namesIn(t, filepath.Dir(empty)); !reflect.DeepEqual(got, []string{".first-empty", ".first-in-use"}) {
		t.Errorf("home holds %v, want no leftover from the refused tries", got)
	}
}

func TestAllListsEveryToolsAccountsAfterTheFirstToolsMain(t *testing.T) {
	d, first, second := twoTools(t)
	write(t, mustCreate(t, d, first, "b-work").StateFile())
	write(t, mustCreate(t, d, second, "a-side").StateFile())
	folderHatDidNotMake(t, first, "a-theirs")

	accounts, _, err := d.All()
	if err != nil {
		t.Fatal(err)
	}

	var got []string
	for _, acct := range accounts {
		got = append(got, string(acct.Tool.ID)+":"+acct.Name)
	}
	want := []string{"first:main", "second:a-side", "first:b-work", "first:a-theirs"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("accounts = %v, want %v", got, want)
	}
}

func namesIn(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	names := []string{}
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	return names
}

func TestAllReturnsANameHatMadeUnderTwoToolsBesideTheList(t *testing.T) {
	d, first, second := twoTools(t)
	write(t, mustCreate(t, d, first, "work").StateFile())
	write(t, mustCreate(t, d, second, "work").StateFile())
	write(t, mustCreate(t, d, second, "side").StateFile())

	accounts, clashes, err := d.All()
	if err != nil {
		t.Fatal(err)
	}

	if len(accounts) != 2 || accounts[1].Name != "side" {
		t.Errorf("accounts = %+v, want main and side", accounts)
	}
	if len(clashes) != 1 || len(clashes[0].Accounts) != 2 || clashes[0].Accounts[0].Dir != first.Home.AccountDir("work") || clashes[0].Accounts[1].Dir != second.Home.AccountDir("work") {
		t.Errorf("clashes = %+v, want work under both tools", clashes)
	}
}

func TestAllListsANameOnceAsTheAccountItStarts(t *testing.T) {
	d, first, second := twoTools(t)
	folderHatDidNotMake(t, first, "work")
	write(t, mustCreate(t, d, second, "work").StateFile())

	accounts, clashes, err := d.All()
	if err != nil {
		t.Fatal(err)
	}

	if len(accounts) != 2 || accounts[1].Tool.ID != second.ID || accounts[1].Kind != Managed || len(clashes) != 0 {
		t.Errorf("accounts = %+v, clashes = %+v, want main and the work hat made", accounts, clashes)
	}
}

func TestAllListsAFolderHoldingAnyFileItsToolListsBy(t *testing.T) {
	home := t.TempDir()
	listedByMarker := madeUpTool(home, "quiet")
	listedByMarker.Home.ListedBy = []string{".hat", "started-here"}
	d := Directory{Tools: []tool.Tool{listedByMarker}}
	mustCreate(t, d, listedByMarker, "made-by-hat")
	write(t, filepath.Join(listedByMarker.Home.AccountDir("started"), "started-here"))
	if err := os.Mkdir(listedByMarker.Home.AccountDir("never-started"), 0o755); err != nil {
		t.Fatal(err)
	}

	accounts, _, err := d.All()
	if err != nil {
		t.Fatal(err)
	}

	var got []string
	for _, acct := range accounts {
		got = append(got, acct.Name)
	}
	if want := []string{"main", "made-by-hat", "started"}; !reflect.DeepEqual(got, want) {
		t.Errorf("accounts = %v, want %v", got, want)
	}
}
