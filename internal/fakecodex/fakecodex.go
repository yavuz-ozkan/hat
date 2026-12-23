// Package fakecodex stands in for Codex, so tests and a person trying hat
// out can start "codex" without the real one, a browser, or a sign-in. hat
// never imports it, so it isn't in the shipped binary. The command in the
// standin folder builds it as a program.
//
// It appends one line of JSON per start to the file FAKECODEX_LOG names: its
// arguments, the variables hat sets for an account, and each -c setting
// decoded the way Codex decodes one. Then it answers the two commands hat
// signs in with, and exits with ExitCode for anything else:
//
//	login          writes auth.json in CODEX_HOME, as a sign-in kept in a file does
//	login status   succeeds when that file is there
//
// With FAKECODEX=sign-in-abandoned, login writes nothing, as when the person
// closes the browser window without signing in.
package fakecodex

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// ExitCode is how the stand-in exits after anything but a sign-in command, so
// a test can tell hat passed Codex's own exit code on.
const ExitCode = 3

const cantLog = 100

// Call is one start of the stand-in.
type Call struct {
	Args []string `json:"args"`
	// Env holds the variables whose names start with CODEX_ or
	// AGENT_BROWSER_.
	Env map[string]string `json:"env"`
	// Config is each -c setting, decoded as TOML: a string or a list of
	// strings.
	Config map[string]any `json:"config"`
	// TakenLiterally names the settings whose value wasn't TOML this
	// stand-in reads. Codex takes such a value as the text it is, quotes and
	// escapes included.
	TakenLiterally []string `json:"takenLiterally"`
}

// Main runs the stand-in as the current process.
func Main() {
	call := callFrom(os.Args[1:], os.Environ())
	if err := appendCall(os.Getenv("FAKECODEX_LOG"), call); err != nil {
		fmt.Fprintf(os.Stderr, "fakecodex: couldn't write the log FAKECODEX_LOG names: %v\n", err)
		os.Exit(cantLog)
	}
	os.Exit(answer(os.Getenv("FAKECODEX"), call, os.Stderr))
}

func callFrom(args, environ []string) Call {
	call := Call{Args: args, Env: map[string]string{}, Config: map[string]any{}, TakenLiterally: []string{}}
	for _, kv := range environ {
		name, value, _ := strings.Cut(kv, "=")
		if strings.HasPrefix(name, "CODEX_") || strings.HasPrefix(name, "AGENT_BROWSER_") {
			call.Env[name] = value
		}
	}
	for i := 0; i+1 < len(args); i++ {
		if args[i] != "-c" {
			continue
		}
		key, text, _ := strings.Cut(args[i+1], "=")
		value, isTOML := decodeTOML(text)
		if !isTOML {
			value = text
			call.TakenLiterally = append(call.TakenLiterally, key)
		}
		call.Config[key] = value
		i++
	}
	return call
}

// command is the arguments with the -c settings taken out, which Codex
// accepts in front of any command.
func (c Call) command() []string {
	var command []string
	for i := 0; i < len(c.Args); i++ {
		if c.Args[i] == "-c" {
			i++
			continue
		}
		command = append(command, c.Args[i])
	}
	return command
}

func answer(mode string, call Call, stderr io.Writer) int {
	signIn := filepath.Join(call.Env["CODEX_HOME"], "auth.json")
	switch command := call.command(); {
	case slices.Equal(command, []string{"login"}):
		if mode == "sign-in-abandoned" {
			return 0
		}
		if err := os.WriteFile(signIn, []byte("{}"), 0o600); err != nil {
			fmt.Fprintf(stderr, "fakecodex: %v\n", err)
			return 1
		}
		return 0
	case slices.Equal(command, []string{"login", "status"}):
		if _, err := os.Stat(signIn); err != nil {
			fmt.Fprintln(stderr, "Not logged in")
			return 1
		}
		return 0
	}
	return ExitCode
}

func appendCall(path string, call Call) error {
	line, err := json.Marshal(call)
	if err != nil {
		return err
	}
	log, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	if _, err := log.Write(append(line, '\n')); err != nil {
		log.Close()
		return err
	}
	return log.Close()
}

// ReadCalls is every start logged in path, oldest first. A log that doesn't
// exist yet means the stand-in was never started.
func ReadCalls(path string) ([]Call, error) {
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var calls []Call
	for _, line := range strings.Split(strings.TrimSpace(string(data)), "\n") {
		if line == "" {
			continue
		}
		var call Call
		if err := json.Unmarshal([]byte(line), &call); err != nil {
			return nil, err
		}
		calls = append(calls, call)
	}
	return calls, nil
}
