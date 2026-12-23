package cli

import (
	"encoding/json"
	"fmt"
	"sync"
	"time"

	"github.com/yavuz-ozkan/hat/internal/account"
	"github.com/yavuz-ozkan/hat/internal/run"
	"github.com/yavuz-ozkan/hat/internal/terminal"
	"github.com/yavuz-ozkan/hat/internal/usage"
)

// reading is one way "hat usage" gets plan limits: what a row calls it, and
// the rows it gives for accounts whose limits hat reads.
type reading struct {
	source string
	rows   func([]account.Account) []usage.Row
}

func (a App) usage(args []string) int {
	statusLineOwner := a.Accounts.Main().Tool.Name
	asJSON, how := false, reading{usage.FromLive, a.liveRows}
	for _, arg := range args {
		switch arg {
		case "--json":
			asJSON = true
		case "--recorded":
			how = reading{usage.FromRecorded, a.recordedRows}
		case "--live":
			return a.fail(exitBadArgs, "hat usage asks Anthropic right now by default, so --live is gone. Run hat usage, or hat usage --recorded to read only what %s's status line saved.", statusLineOwner)
		default:
			return a.fail(exitBadArgs, "usage doesn't take %q. Run hat usage, add --json for machine-readable output, or --recorded to read only what %s's status line saved.", arg, statusLineOwner)
		}
	}
	accounts, clashes, err := a.Accounts.All()
	if err != nil {
		return a.fail(exitFailed, "couldn't list accounts in %s: %v", a.Layout.Home, err)
	}
	for _, clash := range clashes {
		say(a.Err, "hat: warning: %s", twoAccounts(clash))
	}
	rows := rowsFor(accounts, how)

	if asJSON {
		encoder := json.NewEncoder(a.Out)
		encoder.SetIndent("", "  ")
		if err := encoder.Encode(rows); err != nil {
			return a.fail(exitFailed, "%v", err)
		}
		return exitOK
	}
	style := usage.Style{}
	if terminal.ColorOK() {
		style = usage.Colors
	}
	usage.Render(a.Out, rows, style, time.Now())
	if how.source == usage.FromLive {
		fmt.Fprintf(a.Out, "%s%s%s\n", style.Dim, usage.LiveFooter, style.Reset)
	}
	return exitOK
}

// rowsFor is one row per account, in the order given. An account of a tool
// with a LimitsNote gets the note: hat reads nothing of its sign-in and asks
// nobody about it.
func rowsFor(accounts []account.Account, how reading) []usage.Row {
	var limitsRead []account.Account
	for _, acct := range accounts {
		if acct.Tool.LimitsNote == "" {
			limitsRead = append(limitsRead, acct)
		}
	}
	measured := how.rows(limitsRead)
	rows := make([]usage.Row, 0, len(accounts))
	for _, acct := range accounts {
		if acct.Tool.LimitsNote != "" {
			rows = append(rows, usage.WithoutLimits(acct, how.source))
			continue
		}
		rows, measured = append(rows, measured[0]), measured[1:]
	}
	return rows
}

func (a App) recordedRows(accounts []account.Account) []usage.Row {
	rows := make([]usage.Row, 0, len(accounts))
	for _, acct := range accounts {
		rows = append(rows, a.recordedRow(acct))
	}
	return rows
}

func (a App) recordedRow(acct account.Account) usage.Row {
	return usage.Recorded(acct, a.usageFile(acct), time.Now())
}

// liveRows asks Anthropic for every account at the same time, so a network
// that doesn't answer costs one timeout, not one per account. An account
// whose check fails falls back to what its status line recorded, read after
// the check so a window that reset while hat waited is left out.
func (a App) liveRows(accounts []account.Account) []usage.Row {
	for _, acct := range accounts {
		if usage.NeedsRenewal(acct, time.Now()) {
			a.renew(acct)
		}
	}
	rows := make([]usage.Row, len(accounts))
	var asking sync.WaitGroup
	for i, acct := range accounts {
		asking.Go(func() {
			live := a.LiveUsage.Measure(acct)
			rows[i] = usage.LiveOrRecorded(live, a.recordedRow(acct))
		})
	}
	asking.Wait()
	return rows
}

func (a App) renew(acct account.Account) {
	program, err := acct.Tool.Locate()
	if err != nil {
		say(a.Err, "hat: warning: couldn't renew %s's expired sign-in: %v", acct.Name, err)
		return
	}
	say(a.Err, "Renewing %s's expired sign-in through %s...", acct.Name, acct.Tool.Name)
	set, unset := acct.Environment()
	a.RenewSignIn(program, run.Env(set, unset...), acct.Dir)
}
