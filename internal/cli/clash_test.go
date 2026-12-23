package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yavuz-ozkan/hat/internal/account"
	"github.com/yavuz-ozkan/hat/internal/tool"
)

// madeUpTool keeps accounts in ~/.<id>-<name>. Only a hat that lists two
// tools can meet one name under both.
func madeUpTool(home, id, name string) tool.Tool {
	return tool.Tool{
		ID:   tool.ID(id),
		Name: name,
		Home: tool.Home{
			Main:          filepath.Join(home, "."+id),
			AccountPrefix: filepath.Join(home, "."+id+"-"),
			Markers:       []string{".hat"},
		},
	}
}

func TestANameHatMadeUnderTwoToolsIsNeitherStartedNorDeleted(t *testing.T) {
	home := t.TempDir()
	first, second := madeUpTool(home, "first", "First"), madeUpTool(home, "second", "Second")
	errOut := &bytes.Buffer{}
	app := App{Layout: testLayout(home), Accounts: account.Directory{Tools: []tool.Tool{first, second}}, Out: &bytes.Buffer{}, Err: errOut}
	for _, owner := range []tool.Tool{first, second} {
		if _, err := app.Accounts.Create(mustName(t, "work"), owner); err != nil {
			t.Fatal(err)
		}
	}

	for _, args := range [][]string{{"work"}, {"rm", "work"}} {
		errOut.Reset()

		code := app.Run(args)

		refusal := errOut.String()
		if code != exitBadArgs || !strings.Contains(refusal, "work is two accounts: First in "+first.Home.AccountDir("work")+" and Second in "+second.Home.AccountDir("work")) {
			t.Errorf("%v: exit %d, printed %q", args, code, refusal)
		}
		for _, owner := range []tool.Tool{first, second} {
			if _, err := os.Stat(owner.Home.AccountDir("work")); err != nil {
				t.Errorf("%v: %v", args, err)
			}
		}
	}
}
