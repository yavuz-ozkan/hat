package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/yavuz-ozkan/hat/internal/usage"
)

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

// nothingMayBeSent is every test's checker until the test sets its own, so a
// command that asks Anthropic when it shouldn't fails the test.
func nothingMayBeSent(t *testing.T) usage.Checker {
	t.Helper()
	refuse := roundTrip(func(req *http.Request) (*http.Response, error) {
		t.Errorf("hat sent a request to %s", req.URL)
		return nil, errors.New("this test allows no requests")
	})
	return usage.Checker{Client: &http.Client{Transport: refuse}, Endpoint: usage.Endpoint, Now: time.Now}
}

// signedIn is a credentials file whose sign-in is good for centuries.
func signedIn(token string) string {
	return fmt.Sprintf(`{"claudeAiOauth":{"accessToken":%q,"expiresAt":32503680000000}}`, token)
}

func TestUsageAsksEachAccountAndShowsTheRecordForOneThatFails(t *testing.T) {
	h := newHarness(t)
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	h.runStatusLine(t, statusLineInput)
	mainsRecord := h.app.usageFile(h.app.Accounts.Main())
	recorded, err := os.ReadFile(mainsRecord)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(mainsRecord); err != nil {
		t.Fatal(err)
	}
	mustWrite(t, filepath.Join(h.claude.Home.Main, ".credentials.json"), signedIn("main-token"))
	work := h.created(t, "work")
	if err := h.app.prepare(work); err != nil {
		t.Fatal(err)
	}
	mustWrite(t, work.SignInFile(), signedIn("work-token"))
	// Main's status line records while hat waits for an answer about main,
	// and hat must still show it.
	anthropic := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.Header.Get("Authorization") == "Bearer work-token" {
			fmt.Fprint(w, `{"limits":[{"kind":"weekly_all","percent":42}]}`)
			return
		}
		_ = os.WriteFile(mainsRecord, recorded, 0o600)
		w.WriteHeader(http.StatusInternalServerError)
	}))
	t.Cleanup(anthropic.Close)
	h.app.LiveUsage = usage.Checker{Client: anthropic.Client(), Endpoint: anthropic.URL, Now: time.Now}
	h.out.Reset()

	code := h.app.Run([]string{"usage", "--json"})

	var rows []usage.Row
	if err := json.Unmarshal(h.out.Bytes(), &rows); code != exitOK || err != nil || len(rows) != 2 {
		t.Fatalf("exit %d, %v: %s", code, err, h.out)
	}
	if main := rows[0]; main.Account != "main" || main.Source != usage.FromRecorded || len(main.Limits) != 2 || main.Problem == nil || main.Problem.Code != usage.UnexpectedResponse {
		t.Errorf("main = %+v", main)
	}
	if work := rows[1]; work.Account != "work" || work.Source != usage.FromLive || len(work.Limits) != 1 || work.Problem != nil {
		t.Errorf("work = %+v", work)
	}
}

func TestUsageAsksEveryAccountAtTheSameTime(t *testing.T) {
	h := newHarness(t)
	mustWrite(t, filepath.Join(h.claude.Home.Main, ".credentials.json"), signedIn("main-token"))
	work := h.created(t, "work")
	if err := h.app.prepare(work); err != nil {
		t.Fatal(err)
	}
	mustWrite(t, work.SignInFile(), signedIn("work-token"))
	arrived, bothArrived := make(chan struct{}, 2), make(chan struct{})
	go func() {
		<-arrived
		<-arrived
		close(bothArrived)
	}()
	// Answers only once both accounts are asking, which never happens if hat
	// waits for one answer before asking for the next.
	anthropic := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		arrived <- struct{}{}
		select {
		case <-bothArrived:
			fmt.Fprint(w, `{"limits":[{"kind":"weekly_all","percent":42}]}`)
		case <-time.After(5 * time.Second):
			w.WriteHeader(http.StatusServiceUnavailable)
		}
	}))
	t.Cleanup(anthropic.Close)
	h.app.LiveUsage = usage.Checker{Client: anthropic.Client(), Endpoint: anthropic.URL, Now: time.Now}

	code := h.app.Run([]string{"usage", "--json"})

	var rows []usage.Row
	if err := json.Unmarshal(h.out.Bytes(), &rows); code != exitOK || err != nil || len(rows) != 2 {
		t.Fatalf("exit %d, %v: %s", code, err, h.out)
	}
	for _, row := range rows {
		if row.Problem != nil || row.Source != usage.FromLive {
			t.Errorf("%s = %+v", row.Account, row)
		}
	}
}

func TestUsageTextSaysAskingAnthropicIsUnofficial(t *testing.T) {
	h := newHarness(t)

	code := h.app.Run([]string{"usage"})

	if code != exitOK || !strings.Contains(h.out.String(), "Unofficial") {
		t.Errorf("exit %d, printed %q", code, h.out)
	}
}

// anthropicAnsweringOnly stands in for Anthropic: it answers a check made with
// token and fails the test for any other, a Codex account's above all.
func anthropicAnsweringOnly(t *testing.T, token string) usage.Checker {
	t.Helper()
	anthropic := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if sent := req.Header.Get("Authorization"); sent != "Bearer "+token {
			t.Errorf("hat sent %q to Anthropic", sent)
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		fmt.Fprint(w, `{"limits":[{"kind":"weekly_all","percent":42}]}`)
	}))
	t.Cleanup(anthropic.Close)
	return usage.Checker{Client: anthropic.Client(), Endpoint: anthropic.URL, Now: time.Now}
}

// homeWithBothToolsAccounts holds Codex accounts in every state and one
// signed-in Claude account, work, that sorts after them.
func homeWithBothToolsAccounts(t *testing.T) (h harness, theirs string) {
	t.Helper()
	h = harnessWithCodex(t)
	h.signedInCodexAccount(t, "side")
	if _, err := h.app.Accounts.Create(mustName(t, "fresh"), h.codex); err != nil {
		t.Fatal(err)
	}
	theirs = h.codex.Home.AccountDir("theirs")
	mustWrite(t, filepath.Join(theirs, "installation_id"), "made-up-id")
	if err := os.Mkdir(h.codex.Home.AccountDir("never-started"), 0o755); err != nil {
		t.Fatal(err)
	}
	work := h.created(t, "work")
	if err := h.app.prepare(work); err != nil {
		t.Fatal(err)
	}
	mustWrite(t, work.SignInFile(), signedIn("work-token"))
	return h, theirs
}

func usageRows(t *testing.T, h harness, args ...string) []map[string]any {
	t.Helper()
	code := h.app.Run(append([]string{"usage", "--json"}, args...))
	var rows []map[string]any
	if err := json.Unmarshal(h.out.Bytes(), &rows); code != exitOK || err != nil {
		t.Fatalf("exit %d, %v: %s", code, err, h.out)
	}
	return rows
}

func TestUsageNotesACodexAccountWithoutReadingOrSendingItsSignIn(t *testing.T) {
	h, theirs := homeWithBothToolsAccounts(t)
	h.app.LiveUsage = anthropicAnsweringOnly(t, "work-token")

	rows := usageRows(t, h)

	startTheirs := "CODEX_HOME=" + theirs + " codex"
	if runtime.GOOS == "windows" {
		startTheirs = "$env:CODEX_HOME='" + theirs + "'; codex"
	}
	note := "hat doesn't show Codex plan limits yet."
	notSignedIn := func(run string) map[string]any {
		return map[string]any{"code": "not_signed_in", "message": "Not signed in. Run: " + run}
	}
	if len(rows) != 5 {
		t.Fatalf("rows = %v, want main, fresh, side, work, theirs", rows)
	}
	work := rows[3]
	if work["account"] != "work" || work["tool"] != "claude" || work["source"] != "live" || work["problem"] != nil || len(work["limits"].([]any)) != 1 {
		t.Errorf("work = %v, want the Claude account's own limits, asked live", work)
	}
	want := []map[string]any{
		{"account": "main", "kind": "main", "tool": "claude", "email": "", "limits": []any{}, "asOf": nil, "source": "live", "problem": notSignedIn("claude, then /login")},
		{"account": "fresh", "kind": "managed", "tool": "codex", "email": "", "limits": []any{}, "asOf": nil, "source": "live", "problem": notSignedIn("hat fresh"), "note": note},
		{"account": "side", "kind": "managed", "tool": "codex", "email": "", "limits": []any{}, "asOf": nil, "source": "live", "note": note},
		work,
		{"account": "theirs", "kind": "unmanaged", "tool": "codex", "email": "", "limits": []any{}, "asOf": nil, "source": "live", "problem": notSignedIn(startTheirs), "note": note},
	}
	if !reflect.DeepEqual(rows, want) {
		t.Errorf("rows = %v\nwant   %v", rows, want)
	}
	if strings.Contains(h.out.String(), "made-up-codex-token") {
		t.Error("hat printed a Codex account's token")
	}
}

func TestRecordedUsageNotesACodexAccountWithoutReadingItsSignIn(t *testing.T) {
	h, _ := homeWithBothToolsAccounts(t)

	rows := usageRows(t, h, "--recorded")

	// Reading side's sign-in would find a token and report that no usage was
	// recorded for it, as it does for work.
	side := map[string]any{"account": "side", "kind": "managed", "tool": "codex", "email": "", "limits": []any{}, "asOf": nil, "source": "recorded", "note": "hat doesn't show Codex plan limits yet."}
	if len(rows) != 5 || !reflect.DeepEqual(rows[2], side) {
		t.Errorf("rows = %v, want side as %v", rows, side)
	}
	if problem, _ := rows[3]["problem"].(map[string]any); rows[3]["account"] != "work" || problem["code"] != usage.NoUsageRecorded {
		t.Errorf("work = %v, want the Claude account with nothing recorded", rows[3])
	}
}

func TestUsageShowsAFolderHatDidNotMakeBesideHatsAccountOfTheSameName(t *testing.T) {
	h := harnessWithCodex(t)
	theirs := h.claude.Home.AccountDir("pers")
	mustWrite(t, filepath.Join(theirs, ".claude.json"), `{"oauthAccount":{"emailAddress":"pers@example.com"}}`)
	if _, err := h.app.Accounts.Create(mustName(t, "pers"), h.codex); err != nil {
		t.Fatal(err)
	}

	rows := usageRows(t, h, "--recorded")

	if len(rows) != 3 || rows[1]["account"] != "pers" || rows[1]["tool"] != "codex" || rows[1]["kind"] != "managed" || rows[2]["account"] != "pers" || rows[2]["tool"] != "claude" || rows[2]["kind"] != "unmanaged" || rows[2]["email"] != "pers@example.com" {
		t.Errorf("rows = %v, want main, hat's Codex pers, then the Claude pers hat didn't make", rows)
	}
}

func TestUsageTextSaysWhetherACodexAccountIsSignedIn(t *testing.T) {
	h := harnessWithCodex(t)
	h.signedInCodexAccount(t, "side")
	if _, err := h.app.Accounts.Create(mustName(t, "fresh"), h.codex); err != nil {
		t.Fatal(err)
	}

	code := h.app.Run([]string{"usage", "--recorded"})

	want := "fresh      Codex\n" +
		"  Not signed in. Run: hat fresh\n" +
		"  hat doesn't show Codex plan limits yet.\n" +
		"\n" +
		"side       Codex\n" +
		"  Signed in. hat doesn't show Codex plan limits yet.\n"
	if code != exitOK || !strings.Contains(h.out.String(), want) {
		t.Errorf("exit %d, printed %q, want it to hold %q", code, h.out, want)
	}
}

func TestUsageShowsBothAccountsOfANameThatIsTwoAndSaysWhyNeitherStarts(t *testing.T) {
	h := harnessWithCodex(t)
	work := h.created(t, "work")
	if err := h.app.prepare(work); err != nil {
		t.Fatal(err)
	}
	if _, err := h.app.Accounts.Create(mustName(t, "work"), h.codex); err != nil {
		t.Fatal(err)
	}

	rows := usageRows(t, h, "--recorded")

	if len(rows) != 3 || rows[1]["account"] != "work" || rows[1]["tool"] != "claude" || rows[2]["account"] != "work" || rows[2]["tool"] != "codex" {
		t.Errorf("rows = %v, want main and work under each tool", rows)
	}
	if warned := h.err.String(); !strings.HasPrefix(warned, "hat: warning: work is two accounts: Claude in "+work.Dir+" and Codex in ") {
		t.Errorf("stderr = %q", warned)
	}
}
