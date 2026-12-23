// Package account turns a name into an account: one sign-in for one tool,
// kept in a folder under that tool's prefix.
package account

import (
	"cmp"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/yavuz-ozkan/hat/internal/share"
	"github.com/yavuz-ozkan/hat/internal/tool"
)

type Kind int

const (
	Main Kind = iota
	Managed
	Unmanaged
)

// Name is an account name a person may type. The field is unexported so the
// only way to get one is ParseName.
type Name struct{ text string }

var validName = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)

func ParseName(text string) (Name, error) {
	if !validName.MatchString(text) {
		return Name{}, fmt.Errorf("%q isn't a usable account name. Use lowercase letters, digits, and dashes, starting with a letter or digit, like work or client-a", text)
	}
	return Name{text: text}, nil
}

func (n Name) String() string {
	return n.text
}

// Account is one sign-in for one tool: a folder.
type Account struct {
	Name string
	Tool tool.Tool
	Kind Kind
	Dir  string
}

func (a Account) SignInFile() string {
	return filepath.Join(a.Dir, a.Tool.Home.SignInFile)
}

func (a Account) SignedIn() bool {
	_, err := os.Stat(a.SignInFile())
	return !os.IsNotExist(err)
}

func (a Account) StateFile() string {
	if a.Kind == Main {
		return a.Tool.Home.MainStateFile
	}
	return filepath.Join(a.Dir, a.Tool.Home.StateFile)
}

func (a Account) Environment() (set map[string]string, unset []string) {
	if a.Kind == Main {
		return map[string]string{}, []string{a.Tool.Home.EnvVar}
	}
	return map[string]string{a.Tool.Home.EnvVar: a.Dir}, nil
}

// StartHint is what a person types to start the account: hat and its name
// for one hat made, the tool's own command for main, and for a folder hat
// didn't make, the tool's variable and command in the syntax of their shell.
func (a Account) StartHint() string {
	switch a.Kind {
	case Main:
		return a.Tool.Command
	case Managed:
		return "hat " + a.Name
	default:
		return withVariable(a.Tool.Home.EnvVar, a.Dir, a.Tool.Command)
	}
}

// Lookup is what a name means on disk. Sealed: Found, Free, Foreign, Clash.
type Lookup interface{ lookup() }

type Found struct{ Account Account }    // one folder hat made has the name
type Free struct{}                      // no folder under any tool's prefix
type Foreign struct{ Account Account }  // only a folder hat didn't make has it
type Clash struct{ Accounts []Account } // hat made a folder for it under two tools

func (Found) lookup()   {}
func (Free) lookup()    {}
func (Foreign) lookup() {}
func (Clash) lookup()   {}

// Directory is the accounts on this machine, across tools.
type Directory struct{ Tools []tool.Tool }

// Main is the account "hat usage" calls main: the first tool's own folder,
// the one its plain command runs.
func (d Directory) Main() Account {
	first := d.Tools[0]
	return Account{Name: "main", Tool: first, Kind: Main, Dir: first.Home.Main}
}

// Lookup ranks what it finds under every tool's prefix: a folder hat made
// beats one it didn't, so accounts that start today keep starting.
func (d Directory) Lookup(name Name) Lookup {
	var holders folders
	for _, t := range d.Tools {
		dir := t.Home.AccountDir(name.text)
		if _, err := os.Stat(dir); os.IsNotExist(err) {
			continue
		}
		holders.add(Account{Name: name.text, Tool: t, Kind: kindOf(t.Home, dir), Dir: dir})
	}
	return holders.lookup()
}

// folders are the folders one name has, across tools, in tool order.
type folders struct{ made, foreign []Account }

func (f *folders) add(acct Account) {
	if acct.Kind == Managed {
		f.made = append(f.made, acct)
	} else {
		f.foreign = append(f.foreign, acct)
	}
}

func (f folders) lookup() Lookup {
	switch {
	case len(f.made) == 1:
		return Found{Account: f.made[0]}
	case len(f.made) > 1:
		return Clash{Accounts: f.made}
	case len(f.foreign) > 0:
		return Foreign{Account: f.foreign[0]}
	default:
		return Free{}
	}
}

// ErrTaken means a folder for the name appeared while the person was
// answering. The caller looks again.
var ErrTaken = errors.New("a folder for this account appeared meanwhile")

// Create claims the folder in one step: a temporary folder with the marker
// inside, renamed into place. A crash leaves nothing or a marked folder,
// never an unmarked one hat would then refuse. The temporary folder is
// readable only by its owner, as MkdirTemp makes it, and named outside every
// tool's prefix, so a leftover is never listed as an account.
func (d Directory) Create(name Name, t tool.Tool) (Account, error) {
	acct := Account{Name: name.text, Tool: t, Kind: Managed, Dir: t.Home.AccountDir(name.text)}
	// Unix renames over an empty folder, which would take one hat didn't make.
	if _, err := os.Lstat(acct.Dir); err == nil {
		return Account{}, ErrTaken
	}
	unfinished, err := os.MkdirTemp(filepath.Dir(acct.Dir), ".hat-new-*")
	if err != nil {
		return Account{}, err
	}
	defer os.RemoveAll(unfinished)
	if err := writeMarker(t.Home, unfinished); err != nil {
		return Account{}, err
	}
	if err := os.Rename(unfinished, acct.Dir); err != nil {
		if _, statErr := os.Lstat(acct.Dir); statErr == nil {
			return Account{}, ErrTaken
		}
		return Account{}, err
	}
	return acct, nil
}

// All is the first tool's main account, then every account a name would
// start or be refused as, sorted by kind and then name, so no name is listed
// twice. A name hat made a folder for under two tools comes back as a Clash
// beside the list, since it is neither tool's account until one is renamed.
func (d Directory) All() ([]Account, []Clash, error) {
	byName := map[string]*folders{}
	for _, t := range d.Tools {
		found, err := foldersOf(t)
		if err != nil {
			return nil, nil, err
		}
		for _, acct := range found {
			if byName[acct.Name] == nil {
				byName[acct.Name] = &folders{}
			}
			byName[acct.Name].add(acct)
		}
	}
	var accounts []Account
	var clashes []Clash
	for _, holders := range byName {
		switch found := holders.lookup().(type) {
		case Found:
			accounts = append(accounts, found.Account)
		case Foreign:
			accounts = append(accounts, found.Account)
		case Clash:
			clashes = append(clashes, found)
		}
	}
	accounts = slices.DeleteFunc(accounts, func(acct Account) bool { return !acct.listed() })
	slices.SortFunc(accounts, func(a, b Account) int {
		return cmp.Or(cmp.Compare(a.Kind, b.Kind), cmp.Compare(a.Name, b.Name))
	})
	slices.SortFunc(clashes, func(a, b Clash) int {
		return cmp.Compare(a.Accounts[0].Name, b.Accounts[0].Name)
	})
	return append([]Account{d.Main()}, accounts...), clashes, nil
}

// foldersOf is every folder under t's prefix, an account or not.
func foldersOf(t tool.Tool) ([]Account, error) {
	prefix := filepath.Base(t.Home.AccountPrefix)
	entries, err := os.ReadDir(filepath.Dir(t.Home.AccountPrefix))
	if err != nil {
		return nil, err
	}
	var found []Account
	for _, entry := range entries {
		name, ok := strings.CutPrefix(entry.Name(), prefix)
		if !ok || !entry.IsDir() || name == "" {
			continue
		}
		dir := t.Home.AccountDir(name)
		found = append(found, Account{Name: name, Tool: t, Kind: kindOf(t.Home, dir), Dir: dir})
	}
	return found, nil
}

// listed is whether the folder holds a file its tool lists accounts by, and
// its usage has a record to be shown from.
func (a Account) listed() bool {
	if _, recorded := a.Tool.Home.UsageRecord(a.Dir); !recorded {
		return false
	}
	return slices.ContainsFunc(a.Tool.Home.ListedBy, func(file string) bool {
		_, err := os.Stat(filepath.Join(a.Dir, file))
		return err == nil
	})
}

const markerText = "This folder is managed by hat.\n"

func MarkManaged(acct Account) error {
	return writeMarker(acct.Tool.Home, acct.Dir)
}

func writeMarker(home tool.Home, dir string) error {
	path := filepath.Join(dir, markerName(home))
	if _, err := os.Stat(path); err == nil {
		return nil
	}
	return os.WriteFile(path, []byte(markerText), 0o644)
}

func markerName(home tool.Home) string {
	return home.Markers[0]
}

// CheckNotLinked refuses an account folder that is itself a link: deleting
// through it would empty the folder it points to.
func CheckNotLinked(acct Account) error {
	// Go reports a Windows junction as irregular rather than as a symlink.
	if info, err := os.Lstat(acct.Dir); err == nil && info.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 {
		return fmt.Errorf("%s is a link to another folder, so hat won't delete through it. Delete the link itself if you mean to; that leaves the folder it points to alone", acct.Dir)
	}
	return nil
}

// Remove deletes a managed account's folder, its marker last. A folder that
// can't be emptied, say because a running tool holds a file open, still has
// the marker afterwards, so it stays hat's and hat rm can try again.
func Remove(acct Account) error {
	if err := CheckNotLinked(acct); err != nil {
		return err
	}
	if err := MarkManaged(acct); err != nil {
		return err
	}
	entries, err := os.ReadDir(acct.Dir)
	if err != nil {
		return err
	}
	marker := markerName(acct.Tool.Home)
	var firstFailure error
	for _, entry := range entries {
		if entry.Name() == marker {
			continue
		}
		if err := os.RemoveAll(filepath.Join(acct.Dir, entry.Name())); err != nil && firstFailure == nil {
			firstFailure = err
		}
	}
	if firstFailure != nil {
		return firstFailure
	}
	if err := os.Remove(filepath.Join(acct.Dir, marker)); err != nil {
		return err
	}
	if err := os.Remove(acct.Dir); err != nil {
		// Something appeared in the folder, or held it open, after the sweep.
		_ = MarkManaged(acct)
		return err
	}
	return nil
}

func kindOf(home tool.Home, dir string) Kind {
	if hasMarker(home, dir) || madeByPredecessor(home, dir) {
		return Managed
	}
	return Unmanaged
}

func hasMarker(home tool.Home, dir string) bool {
	for _, name := range home.Markers {
		if _, err := os.Stat(filepath.Join(dir, name)); err == nil {
			return true
		}
	}
	return false
}

func madeByPredecessor(home tool.Home, dir string) bool {
	link := home.PredecessorLink
	return link != "" && share.IsLinkTo(filepath.Join(dir, link), filepath.Join(home.Main, link))
}
