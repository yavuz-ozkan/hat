//go:build !windows

package run

import (
	"os/exec"
	"syscall"
)

func (p Program) Interactive(env []string, args []string) (int, error) {
	path, err := exec.LookPath(p.path)
	if err != nil {
		return 1, err
	}
	err = syscall.Exec(path, append([]string{path}, p.withLead(args)...), env)
	return exitCode(err)
}

// maxArgumentBytes is Linux's limit on one argument, its closing NUL
// included.
const maxArgumentBytes = 128 << 10

// fitsACommandLine ignores the margin: Linux limits each argument, and a
// second start passes the same arguments on.
func fitsACommandLine(argv []string, _ int) bool {
	for _, arg := range argv {
		if len(arg) >= maxArgumentBytes {
			return false
		}
	}
	return true
}
