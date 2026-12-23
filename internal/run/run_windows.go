package run

import (
	"os"
	"os/signal"
	"strings"
	"syscall"
	"unicode/utf16"
)

// Interactive runs the program attached to this terminal and returns its exit
// code. Windows can't hand the process over the way Unix exec does, so hat
// waits. Ctrl+C reaches every process on the console, and Windows ends any
// process that doesn't claim it. signal.Ignore doesn't claim it on Windows
// (Go's sigignore is empty there); only signal.Notify does. So hat takes
// the signal and drops it, and the program alone decides what Ctrl+C means.
func (p Program) Interactive(env []string, args []string) (int, error) {
	interrupts := make(chan os.Signal, 1)
	signal.Notify(interrupts, os.Interrupt)
	defer signal.Stop(interrupts)
	return exitCode(p.Attached(env, args))
}

// maxCommandLineUnits is the longest command line CreateProcess takes, in
// UTF-16 units, its closing NUL included.
const maxCommandLineUnits = 32767

// fitsACommandLine measures the line the way Go builds it for CreateProcess:
// each argument escaped, joined by spaces. margin is how much of the limit to
// leave unused.
func fitsACommandLine(argv []string, margin int) bool {
	escaped := make([]string, len(argv))
	for i, arg := range argv {
		escaped[i] = syscall.EscapeArg(arg)
	}
	line := strings.Join(escaped, " ")
	return len(utf16.Encode([]rune(line))) < maxCommandLineUnits-margin
}
