package cli

import (
	"bufio"
	"fmt"
	"strings"

	"github.com/yavuz-ozkan/hat/internal/account"
	"github.com/yavuz-ozkan/hat/internal/terminal"
	"github.com/yavuz-ozkan/hat/internal/tool"
)

// confirmNewAccount asks before creating an account, because any word hat
// doesn't know, a typo or a guessed command included, reads as an account
// name. Only a yes creates it.
func (a App) confirmNewAccount(name account.Name) bool {
	say(a.Err, "There's no account named %s. %s", name, a.yourAccounts())
	fmt.Fprintf(a.Err, "Create %s? [y/N] ", name)
	answer, _ := bufio.NewReader(a.In).ReadString('\n')
	switch strings.ToLower(strings.TrimSpace(answer)) {
	case "y", "yes":
		return true
	}
	return false
}

// toolForNewAccounts is the tool a new account runs. hat lists one tool, so
// there's nothing to ask.
func (a App) toolForNewAccounts() tool.Tool {
	return a.Accounts.Tools[0]
}

// yourAccounts names the accounts "hat <account>" can start, so a person who
// mistyped one sees the right spelling.
func (a App) yourAccounts() string {
	accounts, err := a.Accounts.All()
	if err != nil {
		return "Run hat help to see the commands."
	}
	var names []string
	for _, acct := range accounts {
		if acct.Kind == account.Managed {
			names = append(names, terminal.Printable(acct.Name))
		}
	}
	if len(names) == 0 {
		return "You have no hat accounts yet."
	}
	return "Your accounts: " + strings.Join(names, ", ") + "."
}
