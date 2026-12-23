package run

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// TestMain lets a test start this test binary as the program under test: it
// saves the arguments it was started with and exits.
func TestMain(m *testing.M) {
	if saveTo := os.Getenv("HAT_TEST_SAVE_ARGS"); saveTo != "" {
		args, _ := json.Marshal(os.Args[1:])
		if err := os.WriteFile(saveTo, args, 0o644); err != nil {
			os.Exit(100)
		}
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func thisProgram(t *testing.T) Program {
	t.Helper()
	program, err := Direct(os.Args[0])
	if err != nil {
		t.Fatal(err)
	}
	return program
}

// startedWith starts program with args and returns the arguments it saw.
func startedWith(t *testing.T, program Program, args ...string) ([]string, error) {
	t.Helper()
	saved := filepath.Join(t.TempDir(), "args.json")
	if err := program.Attached(Env(map[string]string{"HAT_TEST_SAVE_ARGS": saved}), args); err != nil {
		return nil, err
	}
	data, err := os.ReadFile(saved)
	if err != nil {
		t.Fatal(err)
	}
	var seen []string
	if err := json.Unmarshal(data, &seen); err != nil {
		t.Fatal(err)
	}
	return seen, nil
}

func TestEnvSetsAndUnsets(t *testing.T) {
	t.Setenv("HAT_TEST_KEPT", "kept")
	t.Setenv("HAT_TEST_REPLACED", "old")
	t.Setenv("HAT_TEST_REMOVED", "gone")

	env := Env(map[string]string{"HAT_TEST_REPLACED": "new", "HAT_TEST_ADDED": "added"}, "HAT_TEST_REMOVED")

	for _, want := range []string{"HAT_TEST_KEPT=kept", "HAT_TEST_REPLACED=new", "HAT_TEST_ADDED=added"} {
		if !slices.Contains(env, want) {
			t.Errorf("env is missing %s", want)
		}
	}
	for _, kv := range env {
		if name := envName(kv); name == "HAT_TEST_REMOVED" || kv == "HAT_TEST_REPLACED=old" {
			t.Errorf("env still has %s", kv)
		}
	}
}

func TestAttachedPassesArgumentsAsData(t *testing.T) {
	args := []string{"--resume", `a b&c "quoted" %PATH% ^ | $(x)`, ""}

	seen, err := startedWith(t, thisProgram(t), args...)

	if err != nil || !slices.Equal(seen, args) {
		t.Errorf("the program saw %q, %v, want %q", seen, err, args)
	}
}

func TestRunningPutsTheScriptAheadOfEveryArgument(t *testing.T) {
	program := thisProgram(t).Running("tool.js")

	seen, err := startedWith(t, program, "--resume")

	if want := []string{"tool.js", "--resume"}; err != nil || !slices.Equal(seen, want) {
		t.Errorf("the program saw %q, %v, want %q", seen, err, want)
	}
}

func TestCanCarryRefusesANulByte(t *testing.T) {
	program := thisProgram(t)

	if err := program.CanCarry([]string{"--resume", "a\x00b"}); err == nil {
		t.Error("CanCarry took an argument holding a NUL byte")
	}
	if _, err := startedWith(t, program, "a\x00b"); err == nil {
		t.Error("the system started a program with a NUL byte in an argument, so CanCarry needn't refuse it")
	}
}

// longestArgument is the longest single argument CanCarry lets program
// carry, found by trying sizes.
func longestArgument(program Program) int {
	fits := func(size int) bool { return program.CanCarry([]string{strings.Repeat("a", size)}) == nil }
	low, high := 0, 1<<20
	for low+1 < high {
		if middle := (low + high) / 2; fits(middle) {
			low = middle
		} else {
			high = middle
		}
	}
	return low
}
