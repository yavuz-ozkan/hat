package usage

import (
	"bytes"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/yavuz-ozkan/hat/internal/account"
	"github.com/yavuz-ozkan/hat/internal/claude"
	"github.com/yavuz-ozkan/hat/internal/layout"
	"github.com/yavuz-ozkan/hat/internal/tool"
)

var now = time.Date(2026, 11, 20, 9, 0, 0, 0, time.UTC)

const okBody = `{"limits":[
  {"kind":"weekly_all","percent":78,"resets_at":"2026-11-20T11:00:00.771886-08:00","scope":null},
  {"kind":"weekly_scoped","percent":100,"resets_at":"2026-11-20T10:59:59-08:00","scope":{"model":{"display_name":"Fable"}}},
  {"kind":"brand_new_limit","percent":5,"resets_at":null}
],"five_hour":null}`

// claudeCode is Claude Code's table for a home, as main.go builds it.
func claudeCode(home string) tool.Tool {
	return claude.New(layout.ForHome(home, layout.UserDirs{Config: filepath.Join(home, "config"), Cache: filepath.Join(home, "cache")}))
}

func accountWithSignIn(t *testing.T, token string, expiresAt time.Time) account.Account {
	t.Helper()
	dir := t.TempDir()
	acct := account.Account{Name: "work", Tool: claudeCode(dir), Kind: account.Managed, Dir: dir}
	if token != "" {
		writeSignIn(t, acct, token, expiresAt)
	}
	state := `{"oauthAccount":{"emailAddress":"work@example.com"}}`
	if err := os.WriteFile(acct.StateFile(), []byte(state), 0o600); err != nil {
		t.Fatal(err)
	}
	return acct
}

func writeSignIn(t *testing.T, acct account.Account, token string, expiresAt time.Time) {
	t.Helper()
	creds := fmt.Sprintf(`{"claudeAiOauth":{"accessToken":%q,"expiresAt":%d}}`, token, expiresAt.UnixMilli())
	if err := os.WriteFile(acct.SignInFile(), []byte(creds), 0o600); err != nil {
		t.Fatal(err)
	}
}

func server(t *testing.T, status int, body string) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer good-token" || r.Header.Get("anthropic-beta") != betaFlag {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.WriteHeader(status)
		fmt.Fprint(w, body)
	}))
	t.Cleanup(srv.Close)
	return srv
}

func checker(srv *httptest.Server) Checker {
	return Checker{Client: srv.Client(), Endpoint: srv.URL, Now: func() time.Time { return now }}
}

func TestMeasureReadsLimitsAndKeepsUnknownKinds(t *testing.T) {
	acct := accountWithSignIn(t, "good-token", now.Add(time.Hour))

	row := checker(server(t, 200, okBody)).Measure(acct)

	if row.Problem != nil {
		t.Fatalf("problem: %+v", row.Problem)
	}
	if row.Email != "work@example.com" || len(row.Limits) != 3 {
		t.Fatalf("row = %+v", row)
	}
	if l := row.Limits[1]; l.Label != "Week" || l.Model != "Fable" || l.Percent != 100 || l.ResetsAt == nil {
		t.Errorf("Fable limit = %+v", l)
	}
	if l := row.Limits[2]; l.Label != "brand_new_limit" || l.ResetsAt != nil {
		t.Errorf("unknown limit = %+v", l)
	}
}

func TestMeasureNotSignedIn(t *testing.T) {
	acct := accountWithSignIn(t, "", time.Time{})

	row := checker(server(t, 200, okBody)).Measure(acct)

	if row.Problem == nil || row.Problem.Code != NotSignedIn || !strings.Contains(row.Problem.Message, "hat work") {
		t.Errorf("problem = %+v", row.Problem)
	}
	if row.Limits == nil {
		t.Error("limits should be an empty list, not null")
	}
}

func TestNeedsRenewal(t *testing.T) {
	cases := []struct {
		name      string
		token     string
		expiresAt time.Time
		want      bool
	}{
		{"expired", "good-token", now.Add(-time.Hour), true},
		{"expires within the minute", "good-token", now.Add(30 * time.Second), true},
		{"fresh", "good-token", now.Add(time.Hour), false},
		{"not signed in", "", time.Time{}, false},
	}
	for _, c := range cases {
		acct := accountWithSignIn(t, c.token, c.expiresAt)
		if got := NeedsRenewal(acct, now); got != c.want {
			t.Errorf("%s: NeedsRenewal = %v, want %v", c.name, got, c.want)
		}
	}
}

func TestMeasureReadsSignInRenewedByClaude(t *testing.T) {
	acct := accountWithSignIn(t, "good-token", now.Add(-time.Hour))
	writeSignIn(t, acct, "good-token", now.Add(8*time.Hour))

	row := checker(server(t, 200, okBody)).Measure(acct)

	if row.Problem != nil || len(row.Limits) != 3 {
		t.Errorf("row = %+v", row)
	}
}

func TestMeasureExpiredAndNotRenewed(t *testing.T) {
	acct := accountWithSignIn(t, "good-token", now.Add(-time.Hour))

	row := checker(server(t, 200, okBody)).Measure(acct)

	if row.Problem == nil || row.Problem.Code != SignInExpired {
		t.Errorf("problem = %+v", row.Problem)
	}
}

func TestMeasureMapsHTTPErrorsToCodes(t *testing.T) {
	cases := []struct {
		token  string
		status int
		body   string
		code   string
	}{
		{"bad-token", 200, okBody, SignInRejected},
		{"good-token", 429, okBody, RateLimited},
		{"good-token", 500, okBody, UnexpectedResponse},
		{"good-token", 200, "not json", UnexpectedResponse},
		{"good-token", 200, `{"rate_limits":[]}`, UnexpectedResponse},
		{"good-token", 200, `{"limits":[{"kind":"weekly_all","pct":40}]}`, UnexpectedResponse},
		{"good-token", 200, `{"limits":[{"type":"weekly_all","percent":40}]}`, UnexpectedResponse},
	}
	for _, c := range cases {
		acct := accountWithSignIn(t, c.token, now.Add(time.Hour))
		row := checker(server(t, c.status, c.body)).Measure(acct)
		if row.Problem == nil || row.Problem.Code != c.code {
			t.Errorf("token=%s status=%d body=%q: problem = %+v, want %s", c.token, c.status, c.body, row.Problem, c.code)
		}
	}
}

func TestMeasureExplainsAFailedConnectionInPlainWords(t *testing.T) {
	stopped := server(t, 200, okBody)
	stopped.Close()
	cutOff := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Length", "1000")
		fmt.Fprint(w, `{"limits":[`)
	}))
	t.Cleanup(cutOff.Close)
	servers := map[string]*httptest.Server{
		"never connects":                 stopped,
		"cut before the promised length": cutOff,
		"stops partway through":          server(t, 200, `{"limits":[`),
		"ends before any answer":         server(t, 200, ""),
	}
	for name, srv := range servers {
		row := checker(srv).Measure(accountWithSignIn(t, "good-token", now.Add(time.Hour)))

		if row.Problem == nil || row.Problem.Code != Unreachable || row.Problem.Message != couldntReachAnthropic {
			t.Errorf("%s: problem = %+v", name, row.Problem)
		}
	}
}

func TestMeasureKeepsParserWordsOutOfTheMessage(t *testing.T) {
	signInPage := server(t, 200, "<html>Sign in to this network</html>")

	row := checker(signInPage).Measure(accountWithSignIn(t, "good-token", now.Add(time.Hour)))

	if row.Problem == nil || row.Problem.Code != UnexpectedResponse || strings.Contains(row.Problem.Message, "invalid character") {
		t.Errorf("problem = %+v", row.Problem)
	}
}

func TestLiveOrRecordedKeepsAWorkingLiveRow(t *testing.T) {
	live := checker(server(t, 200, okBody)).Measure(accountWithSignIn(t, "good-token", now.Add(time.Hour)))
	recorded := Row{Limits: []Limit{{Kind: "seven_day", Percent: 10}}, Source: FromRecorded}

	row := LiveOrRecorded(live, recorded)

	if row.Source != FromLive || len(row.Limits) != 3 || row.Problem != nil {
		t.Errorf("row = %+v", row)
	}
}

func TestLiveOrRecordedFallsBackWhenTheLiveCheckFails(t *testing.T) {
	live := checker(server(t, 500, okBody)).Measure(accountWithSignIn(t, "good-token", now.Add(time.Hour)))
	seen := now.Add(-time.Hour)
	recorded := Row{Limits: []Limit{{Kind: "seven_day", Percent: 10}}, AsOf: &seen, Source: FromRecorded}

	row := LiveOrRecorded(live, recorded)

	if row.Source != FromRecorded || len(row.Limits) != 1 || row.AsOf != &seen {
		t.Fatalf("row = %+v", row)
	}
	if row.Problem == nil || row.Problem.Code != UnexpectedResponse || !strings.Contains(row.Problem.Message, "status line last saved") {
		t.Errorf("problem = %+v", row.Problem)
	}
}

func TestLiveOrRecordedKeepsTheCommandToRunLast(t *testing.T) {
	live := checker(server(t, 200, okBody)).Measure(accountWithSignIn(t, "expired-token", now.Add(-time.Hour)))
	recorded := Row{Limits: []Limit{{Kind: "seven_day", Percent: 10}}, Source: FromRecorded}

	row := LiveOrRecorded(live, recorded)

	if row.Problem == nil || row.Problem.Code != SignInExpired || !strings.HasSuffix(row.Problem.Message, "sign in again: hat work") {
		t.Errorf("problem = %+v", row.Problem)
	}
}

func TestLiveOrRecordedKeepsTheLiveProblemWhenNothingWasRecorded(t *testing.T) {
	live := checker(server(t, 429, okBody)).Measure(accountWithSignIn(t, "good-token", now.Add(time.Hour)))
	recorded := Row{Limits: []Limit{}, Problem: &Problem{NoUsageRecorded, HowToRecord}, Source: FromRecorded}

	row := LiveOrRecorded(live, recorded)

	if row.Source != FromLive || row.Problem == nil || row.Problem.Code != RateLimited || len(row.Limits) != 0 {
		t.Errorf("row = %+v", row)
	}
}

func TestRenderShowsBarsResetsAndProblems(t *testing.T) {
	resets := now.Add(26 * time.Hour)
	rows := []Row{
		{Account: "main", Email: "main@example.com", Limits: []Limit{{Label: "Week", Model: "Fable", Percent: 100, ResetsAt: &resets}}},
		{Account: "client-a", Limits: []Limit{}, Problem: &Problem{NotSignedIn, "Not signed in. Run: hat client-a"}},
	}
	var out bytes.Buffer

	Render(&out, rows, Style{}, now)

	text := out.String()
	for _, want := range []string{"main@example.com", "Week, Fable", strings.Repeat("█", barWidth), "100%", "resets in 1d 2h", "(no account yet)", "Not signed in. Run: hat client-a"} {
		if !strings.Contains(text, want) {
			t.Errorf("output missing %q:\n%s", want, text)
		}
	}
}

func TestSignInHintIsTheCommandForEachKindOfAccount(t *testing.T) {
	home := t.TempDir()
	table := claudeCode(home)
	separate := account.Account{Name: "personal", Tool: table, Kind: account.Unmanaged, Dir: table.Home.AccountDir("personal")}
	hints := map[string]account.Account{
		"claude, then /login":                  {Name: "main", Tool: table, Kind: account.Main, Dir: table.Home.Main},
		"hat work":                             {Name: "work", Tool: table, Kind: account.Managed, Dir: table.Home.AccountDir("work")},
		separate.StartHint() + ", then /login": separate,
	}
	for want, acct := range hints {
		if got := signInHint(acct); got != want {
			t.Errorf("signInHint(%s) = %q, want %q", acct.Name, got, want)
		}
	}
	if !strings.Contains(separate.StartHint(), "CLAUDE_CONFIG_DIR=") || !strings.HasSuffix(separate.StartHint(), "claude") {
		t.Errorf("a folder hat didn't make starts with %q, want the variable and then claude", separate.StartHint())
	}
}

// toolWithANote is a tool whose limits hat doesn't read.
func toolWithANote() tool.Tool {
	return tool.Tool{ID: "quiet", Name: "Quiet", Command: "quiet", LimitsNote: "hat doesn't show Quiet plan limits yet.", Home: tool.Home{EnvVar: "QUIET_HOME", SignInFile: "sign-in.json"}}
}

func TestWithoutLimitsOnlyLooksWhetherTheSignInFileIsThere(t *testing.T) {
	side := account.Account{Name: "side", Tool: toolWithANote(), Kind: account.Managed, Dir: t.TempDir()}
	// A folder can't be opened as a file, so a row that says signed in never
	// tried to read the sign-in.
	if err := os.Mkdir(side.SignInFile(), 0o755); err != nil {
		t.Fatal(err)
	}

	row := WithoutLimits(side, FromLive)

	if row.Problem != nil || row.Note != "hat doesn't show Quiet plan limits yet." || row.Tool != "quiet" || row.Kind != "managed" || row.Source != FromLive || row.Limits == nil || row.Email != "" || row.AsOf != nil {
		t.Errorf("row = %+v", row)
	}
}

func TestWithoutLimitsSaysHowToSignIn(t *testing.T) {
	side := account.Account{Name: "side", Tool: toolWithANote(), Kind: account.Managed, Dir: t.TempDir()}

	row := WithoutLimits(side, FromRecorded)

	if row.Problem == nil || row.Problem.Code != NotSignedIn || row.Problem.Message != "Not signed in. Run: hat side" || row.Note == "" {
		t.Errorf("row = %+v, problem %+v", row, row.Problem)
	}
}

func TestRenderSaysTheNoteInPlaceOfLimits(t *testing.T) {
	signedIn := account.Account{Name: "side", Tool: toolWithANote(), Kind: account.Managed, Dir: t.TempDir()}
	if err := os.WriteFile(signedIn.SignInFile(), []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	signedOut := account.Account{Name: "fresh", Tool: toolWithANote(), Kind: account.Managed, Dir: t.TempDir()}
	var out bytes.Buffer

	Render(&out, []Row{WithoutLimits(signedIn, FromLive), WithoutLimits(signedOut, FromLive)}, Style{}, now)

	want := "\nside       Quiet\n  Signed in. hat doesn't show Quiet plan limits yet.\n\nfresh      Quiet\n  Not signed in. Run: hat fresh\n  hat doesn't show Quiet plan limits yet.\n\n"
	if out.String() != want {
		t.Errorf("printed %q, want %q", out.String(), want)
	}
}

func TestRowsSayWhichToolTheAccountRuns(t *testing.T) {
	acct := accountWithSignIn(t, "good-token", now.Add(time.Hour))

	live := checker(server(t, 200, okBody)).Measure(acct)
	recorded := Recorded(acct, filepath.Join(t.TempDir(), "none.json"), now)

	if live.Tool != "claude" || recorded.Tool != "claude" {
		t.Errorf("live row is %q's and the recorded row %q's, want claude's", live.Tool, recorded.Tool)
	}
}
