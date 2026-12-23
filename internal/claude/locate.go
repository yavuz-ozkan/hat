package claude

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"

	"github.com/yavuz-ozkan/hat/internal/run"
)

const setupURL = "https://code.claude.com/docs/en/setup"

// locate resolves executable to the program hat will run. A .cmd or .bat is
// what an npm install of Claude Code puts on PATH on Windows.
func locate(executable string) (run.Program, error) {
	program, err := run.Direct(executable)
	var throughShell *run.ErrRunsThroughShell
	switch {
	case errors.As(err, &throughShell):
		return run.Program{}, fmt.Errorf("the Claude Code on your PATH is %s, a script that runs through cmd.exe, which could run commands hidden in the arguments hat passes to it. "+
			"hat needs the native Claude Code install: follow %s, then run hat again", throughShell.Path, setupURL)
	case err != nil:
		return run.Program{}, fmt.Errorf("couldn't find Claude Code (%v). Install it from %s, then run hat again", err, setupURL)
	}
	return program, nil
}

// executable prefers the native installer's copy over whatever PATH finds
// first. On Windows an older npm install often sits earlier in PATH.
func executable(home string) string {
	name := "claude"
	if runtime.GOOS == "windows" {
		name = "claude.exe"
	}
	native := filepath.Join(home, ".local", "bin", name)
	if _, err := os.Stat(native); err == nil {
		return native
	}
	return "claude"
}
