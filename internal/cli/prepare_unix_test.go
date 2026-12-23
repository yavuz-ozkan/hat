//go:build !windows

package cli

import (
	"os"
	"testing"

	"github.com/yavuz-ozkan/hat/internal/account"
)

func TestPrepareMakesTheAccountFolderPrivate(t *testing.T) {
	h := newHarness(t)
	acct := h.created(t, "work")

	if err := h.app.prepare(acct); err != nil {
		t.Fatal(err)
	}

	info, err := os.Stat(acct.Dir)
	if err != nil {
		t.Fatal(err)
	}
	if perm := info.Mode().Perm(); perm != 0o700 {
		t.Errorf("%s has mode %o, want 700", acct.Dir, perm)
	}
}

func TestPrepareMakesAnExistingAccountFolderPrivate(t *testing.T) {
	h := newHarness(t)
	acct := account.Account{Name: "work", Tool: h.claude, Kind: account.Managed, Dir: h.claude.Home.AccountDir("work")}
	if err := os.MkdirAll(acct.Dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := account.MarkManaged(acct); err != nil {
		t.Fatal(err)
	}

	if err := h.app.prepare(acct); err != nil {
		t.Fatal(err)
	}

	info, err := os.Stat(acct.Dir)
	if err != nil {
		t.Fatal(err)
	}
	if perm := info.Mode().Perm(); perm != 0o700 {
		t.Errorf("an earlier 0755 folder is still %o, want 700", perm)
	}
}
