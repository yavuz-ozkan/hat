//go:build !windows

package run

import (
	"os"
	"runtime"
	"strings"
	"testing"
)

func TestCanCarryDrawsTheLineWhereLinuxDoes(t *testing.T) {
	program := thisProgram(t)
	longest := longestArgument(program)

	if _, err := startedWith(t, program, strings.Repeat("a", longest)); err != nil {
		t.Errorf("the system refused a %d-byte argument CanCarry lets through: %v", longest, err)
	}
	// Linux allows one argument 32 pages, so only 4 KiB pages put the limit
	// at 128 KiB. Larger pages start longer arguments than CanCarry allows.
	if runtime.GOOS != "linux" || os.Getpagesize() != 4096 {
		return
	}
	if _, err := startedWith(t, program, strings.Repeat("a", longest+1)); err == nil {
		t.Errorf("Linux started a %d-byte argument CanCarry refuses", longest+1)
	}
}
