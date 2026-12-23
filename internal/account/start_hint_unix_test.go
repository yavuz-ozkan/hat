//go:build !windows

package account

import "testing"

func TestStartHintForAFolderHatDidNotMakeIsAShellCommand(t *testing.T) {
	checkStartHints(t, map[string]string{
		"/home/me/.sometool-theirs":       "SOMETOOL_HOME=/home/me/.sometool-theirs sometool",
		"/home/it's me/.sometool-theirs":  `SOMETOOL_HOME='/home/it'\''s me/.sometool-theirs' sometool`,
		"/home/a $b & c/.sometool-theirs": "SOMETOOL_HOME='/home/a $b & c/.sometool-theirs' sometool",
	})
}
