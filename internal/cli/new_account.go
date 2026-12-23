package cli

import (
	"bufio"
	"fmt"
	"strings"

	"github.com/yavuz-ozkan/hat/internal/account"
	"github.com/yavuz-ozkan/hat/internal/terminal"
	"github.com/yavuz-ozkan/hat/internal/tool"
)

// askWhichTool asks before creating an account, because any word hat doesn't
// know, a typo or a guessed command included, reads as an account name. The
// answer picks the account's tool, so only a tool's ID creates anything.
func (a App) askWhichTool(name account.Name) (picked tool.Tool, ok bool) {
	ids := a.eitherTool(func(t tool.Tool) string { return string(t.ID) })
	say(a.Err, "There's no account named %s. %s", name, a.yourAccounts())
	fmt.Fprintf(a.Err, "Create %s? Type %s to pick its tool, or press Enter to cancel: ", name, ids)
	answer := a.answer()
	if t, isTool := tool.Named(a.Accounts.Tools, answer); isTool {
		return t, true
	}
	switch answer {
	case "", "n", "no":
		say(a.Err, "Nothing was created.")
	default:
		say(a.Err, "Nothing was created. hat needs to know which tool %s is for: run hat %s again and type %s.", name, name, ids)
	}
	return tool.Tool{}, false
}

// answersYes asks a question only a yes goes ahead on.
func (a App) answersYes(question string) bool {
	fmt.Fprint(a.Err, question)
	switch a.answer() {
	case "y", "yes":
		return true
	}
	return false
}

// answer is the line the person typed, as they meant it: without the spaces
// around it and in lowercase.
func (a App) answer() string {
	line, _ := bufio.NewReader(a.In).ReadString('\n')
	return strings.ToLower(strings.TrimSpace(line))
}

// eitherTool names the choice between the tools hat runs, each called what
// called returns: "claude or codex".
func (a App) eitherTool(called func(tool.Tool) string) string {
	var names []string
	for _, t := range a.Accounts.Tools {
		names = append(names, called(t))
	}
	return strings.Join(names, " or ")
}

func toolName(t tool.Tool) string {
	return t.Name
}

// yourAccounts names the accounts "hat <account>" can start and the tool each
// one starts, so a person who mistyped one sees the right spelling.
func (a App) yourAccounts() string {
	accounts, _, err := a.Accounts.All()
	if err != nil {
		return "Run hat help to see the commands."
	}
	var names []string
	for _, acct := range accounts {
		if acct.Kind == account.Managed {
			names = append(names, fmt.Sprintf("%s (%s)", terminal.Printable(acct.Name), acct.Tool.Name))
		}
	}
	if len(names) == 0 {
		return "You have no hat accounts yet."
	}
	return "Your accounts: " + strings.Join(names, ", ") + "."
}
