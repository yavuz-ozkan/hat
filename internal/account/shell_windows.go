package account

import "strings"

// withVariable is command started with variable set to value, as someone
// types it in PowerShell, the shell a Windows terminal opens. A quote inside
// single quotes is written twice there.
func withVariable(variable, value, command string) string {
	return "$env:" + variable + "='" + strings.ReplaceAll(value, "'", "''") + "'; " + command
}
