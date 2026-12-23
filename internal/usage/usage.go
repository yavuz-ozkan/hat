// Package usage shows each account's plan limits.
//
// By default hat asks the endpoint behind Claude Code's own /usage screen
// (live.go). It's the only source that sees every account, headless ones
// included, and the per-model weekly limits, but it isn't documented. When it
// fails for an account, hat shows what "hat statusline" last recorded for it
// instead (recorded.go): data Claude Code hands its status line, documented
// and needing no token. "hat usage --recorded" reads only that.
package usage

import (
	"fmt"
	"time"

	"github.com/yavuz-ozkan/hat/internal/account"
	"github.com/yavuz-ozkan/hat/internal/tool"
)

// Problem codes, stable for anything that reads --json.
const (
	NotSignedIn        = "not_signed_in"
	SignInExpired      = "sign_in_expired"
	SignInRejected     = "sign_in_rejected"
	RateLimited        = "rate_limited"
	Unreachable        = "unreachable"
	UnexpectedResponse = "unexpected_response"
	NoUsageRecorded    = "no_usage_recorded"
)

// Where a row's limits came from, stable for anything that reads --json.
const (
	FromLive     = "live"
	FromRecorded = "recorded"
)

type Limit struct {
	Kind     string     `json:"kind"`
	Label    string     `json:"label"`
	Model    string     `json:"model,omitempty"`
	Percent  float64    `json:"percent"`
	ResetsAt *time.Time `json:"resetsAt,omitempty"`
}

type Problem struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

type Row struct {
	Account string  `json:"account"`
	Kind    string  `json:"kind"`
	Tool    tool.ID `json:"tool"`
	Email   string  `json:"email"`
	Limits  []Limit `json:"limits"`
	// AsOf is when the limits were read: when hat asked Anthropic, or when the
	// status line last recorded them. Source says which.
	AsOf    *time.Time `json:"asOf"`
	Source  string     `json:"source"`
	Problem *Problem   `json:"problem,omitempty"`
	// Note is said in place of limits for a tool whose limits hat doesn't
	// read. It isn't a Problem: nothing is wrong.
	Note string `json:"note,omitempty"`

	// toolName stands where the email would for a tool hat reads no email
	// from.
	toolName string
}

// WithoutLimits is the row for an account of a tool with a LimitsNote: the
// note, and whether the account is signed in. It only looks at whether the
// sign-in file is there. It opens no file of the account's and asks nobody,
// so source is just the kind of check the person asked for.
func WithoutLimits(acct account.Account, source string) Row {
	row := Row{Account: acct.Name, Kind: kindNames[acct.Kind], Tool: acct.Tool.ID, Limits: []Limit{}, Source: source, Note: acct.Tool.LimitsNote, toolName: acct.Tool.Name}
	if !acct.SignedIn() {
		row.Problem = &Problem{NotSignedIn, "Not signed in. Run: " + acct.StartHint()}
	}
	return row
}

// LiveOrRecorded is the live row, unless the live check failed and the status
// line recorded limits for the account. Then it's those limits, with the live
// problem kept so the person sees why the numbers are older. The problem
// comes last because it can end in the command to run.
func LiveOrRecorded(live, recorded Row) Row {
	if live.Problem == nil || len(recorded.Limits) == 0 {
		return live
	}
	live.Limits, live.AsOf, live.Source = recorded.Limits, recorded.AsOf, FromRecorded
	live.Problem = &Problem{live.Problem.Code, "Showing what Claude's status line last saved. " + live.Problem.Message}
	return live
}

var kindNames = map[account.Kind]string{account.Main: "main", account.Managed: "managed", account.Unmanaged: "unmanaged"}

// signInHint is what a person runs to sign acct in. Inside Claude Code, the
// command is /login.
func signInHint(acct account.Account) string {
	switch acct.Kind {
	case account.Main:
		return acct.Tool.Command + ", then /login"
	case account.Managed:
		return "hat " + acct.Name
	default:
		return fmt.Sprintf("start %s with %s=%s, then /login", acct.Tool.Name, acct.Tool.Home.EnvVar, acct.Dir)
	}
}
