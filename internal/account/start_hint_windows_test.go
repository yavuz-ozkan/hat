package account

import "testing"

func TestStartHintForAFolderHatDidNotMakeIsPowerShell(t *testing.T) {
	checkStartHints(t, map[string]string{
		`C:\Users\me\.sometool-theirs`:       `$env:SOMETOOL_HOME='C:\Users\me\.sometool-theirs'; sometool`,
		`C:\Users\it's me\.sometool-theirs`:  `$env:SOMETOOL_HOME='C:\Users\it''s me\.sometool-theirs'; sometool`,
		`C:\Users\a $b & c\.sometool-theirs`: `$env:SOMETOOL_HOME='C:\Users\a $b & c\.sometool-theirs'; sometool`,
	})
}
