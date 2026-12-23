package account

import (
	"testing"

	"github.com/yavuz-ozkan/hat/internal/tool"
)

var someTool = tool.Tool{Command: "sometool", Home: tool.Home{EnvVar: "SOMETOOL_HOME"}}

func TestStartHintForAnAccountHatRunsIsItsOwnCommand(t *testing.T) {
	hints := map[string]Account{
		"sometool": {Name: "main", Tool: someTool, Kind: Main},
		"hat work": {Name: "work", Tool: someTool, Kind: Managed},
	}
	for want, acct := range hints {
		if got := acct.StartHint(); got != want {
			t.Errorf("StartHint of %s = %q, want %q", acct.Name, got, want)
		}
	}
}

// checkStartHints checks what StartHint says for folders hat didn't make.
func checkStartHints(t *testing.T, hintFor map[string]string) {
	t.Helper()
	for dir, want := range hintFor {
		theirs := Account{Name: "theirs", Tool: someTool, Kind: Unmanaged, Dir: dir}
		if got := theirs.StartHint(); got != want {
			t.Errorf("StartHint for %s = %q, want %q", dir, got, want)
		}
	}
}
