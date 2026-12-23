package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func harnessWithWorkAccount(t *testing.T) harness {
	t.Helper()
	h := newHarness(t)
	installStandInClaude(t, h)
	if err := h.app.prepare(h.created(t, "work")); err != nil {
		t.Fatal(err)
	}
	return h
}

func TestLaunchCreatesNothingUnlessThePersonPicksATool(t *testing.T) {
	for _, answer := range []string{"n\n", "\n", "", "yikes\n", "y\n", "c\n"} {
		h := harnessWithWorkAccount(t)
		h.app.CanAsk, h.app.In = true, strings.NewReader(answer)

		code := h.app.Run([]string{"wrok"})

		if code != exitFailed || h.exists(t, "wrok") {
			t.Errorf("answer %q: exit %d, account exists %v", answer, code, h.exists(t, "wrok"))
		}
		if asked := h.err.String(); !strings.Contains(asked, "There's no account named wrok. Your accounts: work (Claude).\nCreate wrok? Type claude or codex to pick its tool, or press Enter to cancel: ") || !strings.Contains(asked, "Nothing was created.") {
			t.Errorf("answer %q: printed %q", answer, asked)
		}
	}
}

func TestAnsweringYesIsToldToNameATool(t *testing.T) {
	h := harnessWithWorkAccount(t)
	h.app.CanAsk, h.app.In = true, strings.NewReader("y\n")

	h.app.Run([]string{"side"})

	if want := "Nothing was created. hat needs to know which tool side is for: run hat side again and type claude or codex.\n"; !strings.HasSuffix(h.err.String(), want) {
		t.Errorf("printed %q, want it to end %q", h.err, want)
	}
}

func TestAskWhichToolTakesAToolsIDHoweverItIsTyped(t *testing.T) {
	for answer, want := range map[string]string{"claude\n": "claude", "Codex\r\n": "codex", " CODEX \n": "codex", "codex": "codex"} {
		h := newHarness(t)
		h.app.In = strings.NewReader(answer)

		if picked, ok := h.app.askWhichTool(mustName(t, "work")); !ok || string(picked.ID) != want {
			t.Errorf("answer %q picked %q, %t, want %s", answer, picked.ID, ok, want)
		}
	}
}

// picksClaudeAfter runs meanwhile, then answers the create question, the way
// something else can act while a person reads it.
type picksClaudeAfter struct{ meanwhile func() }

func (a picksClaudeAfter) Read(p []byte) (int, error) {
	a.meanwhile()
	return copy(p, "claude\n"), nil
}

func TestLaunchLeavesAloneAFolderSomethingElseMadeDuringTheQuestion(t *testing.T) {
	h := harnessWithWorkAccount(t)
	theirs := h.claude.Home.AccountDir("client")
	h.app.CanAsk, h.app.In = true, picksClaudeAfter{func() {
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

	if code != exitBadArgs || h.exists(t, "status") {
		t.Errorf("exit %d, account exists %v", code, h.exists(t, "status"))
	}
	if refusal := h.err.String(); !strings.Contains(refusal, "no account named status") || !strings.Contains(refusal, "run hat status in a terminal, where you can pick Claude or Codex and sign in.") || strings.Contains(refusal, "Create status?") {
		t.Errorf("printed %q", refusal)
	}
}
