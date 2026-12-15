package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yavuz-ozkan/hat/internal/account"
)

func harnessWithWorkAccount(t *testing.T) harness {
	t.Helper()
	h := newHarness(t)
	installStandInClaude(t, h)
	if err := h.app.prepare(account.Named(h.layout, "work")); err != nil {
		t.Fatal(err)
	}
	return h
}

func TestLaunchCreatesNothingUnlessThePersonSaysYes(t *testing.T) {
	for _, answer := range []string{"n\n", "\n", "", "yikes\n"} {
		h := harnessWithWorkAccount(t)
		h.app.CanAsk, h.app.In = true, strings.NewReader(answer)

		code := h.app.Run([]string{"wrok"})

		if code != exitFailed || account.Named(h.layout, "wrok").Exists() {
			t.Errorf("answer %q: exit %d, account exists %v", answer, code, account.Named(h.layout, "wrok").Exists())
		}
		if asked := h.err.String(); !strings.Contains(asked, "Your accounts: work.") || !strings.Contains(asked, "Create wrok? [y/N]") || !strings.Contains(asked, "Nothing was created.") {
			t.Errorf("answer %q: printed %q", answer, asked)
		}
	}
}

func TestConfirmNewAccountTakesYesInAnyCase(t *testing.T) {
	for _, answer := range []string{"y\n", "Y\r\n", "yes\n", " YES \n", "y"} {
		h := newHarness(t)
		h.app.In = strings.NewReader(answer)

		if !h.app.confirmNewAccount("work") {
			t.Errorf("answer %q wasn't taken as yes", answer)
		}
	}
}

// answersYesAfter runs meanwhile, then answers yes, the way something else can
// act while a person reads the question.
type answersYesAfter struct{ meanwhile func() }

func (a answersYesAfter) Read(p []byte) (int, error) {
	a.meanwhile()
	return copy(p, "y\n"), nil
}

func TestLaunchLeavesAloneAFolderSomethingElseMadeDuringTheQuestion(t *testing.T) {
	h := harnessWithWorkAccount(t)
	theirs := account.Named(h.layout, "client").ConfigDir
	h.app.CanAsk, h.app.In = true, answersYesAfter{func() {
		mustWrite(t, filepath.Join(theirs, ".claude.json"), "{}")
	}}

	code := h.app.Run([]string{"client"})

	if code != exitBadArgs || !strings.Contains(h.err.String(), "wasn't made by hat") {
		t.Errorf("exit %d, printed %q", code, h.err)
	}
	if entries, err := os.ReadDir(theirs); err != nil || len(entries) != 1 {
		t.Errorf("hat wrote in a folder it didn't make: %v, %v", entries, err)
	}
}

func TestLaunchWithoutATerminalRefusesANewAccountInsteadOfWaiting(t *testing.T) {
	h := harnessWithWorkAccount(t)

	code := h.app.Run([]string{"status"})

	if code != exitBadArgs || account.Named(h.layout, "status").Exists() {
		t.Errorf("exit %d, account exists %v", code, account.Named(h.layout, "status").Exists())
	}
	if refusal := h.err.String(); !strings.Contains(refusal, "no account named status") || !strings.Contains(refusal, "run hat status in a terminal") || strings.Contains(refusal, "[y/N]") {
		t.Errorf("printed %q", refusal)
	}
}
