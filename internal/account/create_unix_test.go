//go:build !windows

package account

import (
	"os"
	"testing"
)

func TestCreateMakesTheFolderPrivate(t *testing.T) {
	d, first, _ := twoTools(t)

	acct := mustCreate(t, d, first, "work")

	info, err := os.Stat(acct.Dir)
	if err != nil {
		t.Fatal(err)
	}
	if perm := info.Mode().Perm(); perm != 0o700 {
		t.Errorf("%s has mode %o, want 700", acct.Dir, perm)
	}
}
