package run

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDirectRefusesAScriptThatRunsThroughCmd(t *testing.T) {
	script := filepath.Join(t.TempDir(), "tool.cmd")
	if err := os.WriteFile(script, []byte("@echo off\r\n"), 0o755); err != nil {
		t.Fatal(err)
	}

	_, err := Direct(script)

	var throughShell *ErrRunsThroughShell
	if !errors.As(err, &throughShell) || throughShell.Path != script {
		t.Errorf("Direct(%q) = %v, want a refusal naming the script", script, err)
	}
}

func TestCanCarryDrawsTheLineWhereWindowsDoes(t *testing.T) {
	program := thisProgram(t)
	longest := longestArgument(program)

	if _, err := startedWith(t, program, strings.Repeat("a", longest)); err != nil {
		t.Errorf("Windows refused a %d-character argument CanCarry lets through: %v", longest, err)
	}
	if _, err := startedWith(t, program, strings.Repeat("a", longest+1)); err == nil {
		t.Errorf("Windows started a %d-character argument CanCarry refuses", longest+1)
	}
}

func TestCanCarryLeavesAScriptRoomForItsInterpretersSecondStart(t *testing.T) {
	program := thisProgram(t)

	if alone, withScript := longestArgument(program), longestArgument(program.Running("tool.js")); withScript != alone-len("tool.js ")-1024 {
		t.Errorf("longest argument is %d with a script and %d without, want the script, its space, and 1,024 units for the second start taken off", withScript, alone)
	}
}
