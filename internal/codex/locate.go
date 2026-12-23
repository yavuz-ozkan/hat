package codex

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/yavuz-ozkan/hat/internal/run"
)

const installCommand = "npm install -g @openai/codex"

// locate finds Codex without going through cmd.exe. A native codex on PATH
// starts directly. On Windows an npm install puts codex.cmd there instead,
// a script that only runs node with the package's codex.js, so hat runs
// node with that file itself.
func locate() (run.Program, error) {
	program, err := run.Direct("codex")
	var throughShell *run.ErrRunsThroughShell
	switch {
	case errors.As(err, &throughShell):
		return behindNpmScript(throughShell.Path)
	case err != nil:
		return run.Program{}, fmt.Errorf("couldn't find Codex (%v). Install it with %s, then run hat again", err, installCommand)
	}
	return program, nil
}

// behindNpmScript is node running the codex.js that npmScript runs. npm puts
// the package beside its script, and the script prefers a node.exe beside
// itself over the one on PATH, so hat does too.
func behindNpmScript(npmScript string) (run.Program, error) {
	dir := filepath.Dir(npmScript)
	script := filepath.Join(dir, "node_modules", "@openai", "codex", "bin", "codex.js")
	if _, err := os.Stat(script); err != nil {
		return run.Program{}, fmt.Errorf("the Codex on your PATH is %s, a script that runs through cmd.exe, and hat couldn't find the program it starts at %s. Reinstall Codex with %s, then run hat again", npmScript, script, installCommand)
	}
	node := filepath.Join(dir, "node.exe")
	if _, err := os.Stat(node); err != nil {
		node = "node"
	}
	interpreter, err := run.Direct(node)
	if err != nil {
		return run.Program{}, fmt.Errorf("the Codex on your PATH is %s, which needs Node.js, and hat couldn't find a node it can start (%v). Install Node.js from https://nodejs.org, then run hat again", npmScript, err)
	}
	return interpreter.Running(script), nil
}
