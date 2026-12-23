//go:build !windows

package account

import "strings"

// withVariable is command started with variable set to value, as someone
// types it in sh, bash, or zsh.
func withVariable(variable, value, command string) string {
	return variable + "=" + shellWord(value) + " " + command
}

// shellWord is text as one word of a shell command: bare when every
// character is one a shell leaves alone, otherwise in single quotes.
func shellWord(text string) string {
	const leftAlone = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789/._-+:@%,"
	if text != "" && strings.Trim(text, leftAlone) == "" {
		return text
	}
	return "'" + strings.ReplaceAll(text, "'", `'\''`) + "'"
}
