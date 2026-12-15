package terminal

import (
	"os"

	"golang.org/x/term"
)

// SomeoneIsTyping reports whether standard input is a person at a keyboard,
// who can answer a question, rather than a script or a pipe.
func SomeoneIsTyping() bool {
	return term.IsTerminal(int(os.Stdin.Fd()))
}

// NO_COLOR (https://no-color.org) turns color off.
func ColorOK() bool {
	if os.Getenv("NO_COLOR") != "" || !term.IsTerminal(int(os.Stdout.Fd())) {
		return false
	}
	return enableANSI()
}
