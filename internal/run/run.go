// Package run starts a tool's program with no shell in between.
package run

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
)

// Program is an executable hat starts directly, plus arguments that always
// lead (an interpreter's script). It can only be built by Direct, so no
// Program runs through cmd.exe and everything in an argument travels as data.
type Program struct {
	path string
	lead []string
}

// ErrRunsThroughShell reports a .cmd or .bat. The tool that asked turns it
// into its own message, since only the tool knows the fix.
type ErrRunsThroughShell struct{ Path string }

func (e *ErrRunsThroughShell) Error() string {
	return e.Path + " is a script that runs through cmd.exe"
}

// Direct resolves executable to the program hat will run. On Windows it
// refuses a .cmd or .bat: Windows runs those through cmd.exe, and cmd.exe
// acts on characters like "&" in the arguments hat passes along, such as
// folder names and the person's own arguments.
func Direct(executable string) (Program, error) {
	path, err := exec.LookPath(executable)
	if err != nil {
		return Program{}, err
	}
	if runtime.GOOS == "windows" && isBatchFile(path) {
		return Program{}, &ErrRunsThroughShell{Path: path}
	}
	return Program{path: path}, nil
}

// isBatchFile looks at the extension Windows acts on, which drops trailing
// dots and spaces: claude.cmd. and "claude.cmd " both run claude.cmd. A
// PATHEXT entry like ".CMD " makes Go's PATH lookup find such a name.
func isBatchFile(path string) bool {
	ext := strings.ToLower(filepath.Ext(strings.TrimRight(path, ". ")))
	return ext == ".cmd" || ext == ".bat"
}

// Running is p with script as its first argument at every start, for a tool
// that is a script its interpreter runs.
func (p Program) Running(script string) Program {
	return Program{path: p.path, lead: append(slices.Clone(p.lead), script)}
}

func (p Program) Path() string {
	return p.path
}

// Command is p with args, not started yet, for a caller that sets its own
// folder, input, and output.
func (p Program) Command(ctx context.Context, args ...string) *exec.Cmd {
	return exec.CommandContext(ctx, p.path, p.withLead(args)...)
}

// Attached runs p on this terminal and waits for it.
func (p Program) Attached(env, args []string) error {
	cmd := p.Command(context.Background(), args...)
	cmd.Env = env
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	return cmd.Run()
}

func (p Program) withLead(args []string) []string {
	return append(slices.Clone(p.lead), args...)
}

var (
	errNulInArgument = errors.New("an argument holds a NUL character, which no command line can carry")
	errTooLong       = errors.New("the command line is longer than the system starts")
)

// CanCarry reports why the operating system would refuse to start p with
// args: a NUL byte, an escaped command line over 32,767 UTF-16 units on
// Windows, or one argument over 128 KiB on Linux. A program that is a script
// its interpreter runs gets less room on Windows: see secondStartMargin.
func (p Program) CanCarry(args []string) error {
	argv := append([]string{p.path}, p.withLead(args)...)
	for _, arg := range argv {
		if strings.ContainsRune(arg, 0) {
			return errNulInArgument
		}
	}
	if !fitsACommandLine(argv, p.secondStartMargin()) {
		return errTooLong
	}
	return nil
}

// secondStartMargin is the room held back on a command line for a script
// whose interpreter starts the real program again with the same arguments:
// node starts codex.exe from a folder deep inside the package, so the second
// line is longer than the one hat measures by the difference between the two
// paths.
func (p Program) secondStartMargin() int {
	if len(p.lead) == 0 {
		return 0
	}
	return 1024
}

func Env(set map[string]string, unset ...string) []string {
	replaced := slices.Clone(unset)
	for name := range set {
		replaced = append(replaced, name)
	}
	var env []string
	for _, kv := range os.Environ() {
		if !isOneOf(envName(kv), replaced) {
			env = append(env, kv)
		}
	}
	for name, value := range set {
		env = append(env, name+"="+value)
	}
	return env
}

// envName is the variable name in a NAME=value entry. Windows keeps hidden
// per-drive entries like "=C:=C:\dev" whose name starts with "=".
func envName(kv string) string {
	start := 0
	if strings.HasPrefix(kv, "=") {
		start = 1
	}
	if i := strings.Index(kv[start:], "="); i >= 0 {
		return kv[:start+i]
	}
	return kv
}

func isOneOf(name string, names []string) bool {
	for _, candidate := range names {
		if candidate == name || (runtime.GOOS == "windows" && strings.EqualFold(candidate, name)) {
			return true
		}
	}
	return false
}

func exitCode(err error) (int, error) {
	if err == nil {
		return 0, nil
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		return exitErr.ExitCode(), nil
	}
	return 1, err
}
