package fakecodex

import (
	"io"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestDecodeTOMLReadsBasicStringsAndListsOfThem(t *testing.T) {
	cases := map[string]any{
		`"file"`:                         "file",
		`"a \"quoted\" \\ path\nline 2"`: "a \"quoted\" \\ path\nline 2",
		`"\u0007 \u007f \U0001F9E2 \t"`:  "\a \x7f 🧢 \t",
		`"''' stays text"`:               "''' stays text",
		`["C:\\Users\\me", "/home/me"]`:  []string{`C:\Users\me`, "/home/me"},
		`[]`:                             []string{},
	}
	for text, want := range cases {
		if got, isTOML := decodeTOML(text); !isTOML || !reflect.DeepEqual(got, want) {
			t.Errorf("decodeTOML(%s) = %#v, %t, want %#v", text, got, isTOML, want)
		}
	}
}

func TestDecodeTOMLRefusesWhatCodexWouldTakeLiterally(t *testing.T) {
	notTOML := []string{
		"a bare control \x7f character",
		"\"a bare delete \x7f in quotes\"",
		"\"a bare newline \n in quotes\"",
		`"an unknown \q escape"`,
		`"half a \u12 escape"`,
		`"unfinished`,
		`"one" "two"`,
		`["a" "b"]`,
		`plain words`,
	}
	for _, text := range notTOML {
		if got, isTOML := decodeTOML(text); isTOML {
			t.Errorf("decodeTOML(%q) = %#v, want it refused", text, got)
		}
	}
}

func TestCallRecordsSettingsAndTheVariablesHatSets(t *testing.T) {
	args := []string{"-c", `cli_auth_credentials_store="file"`, "-c", "developer_instructions=not \x7f TOML", "resume", "--last"}
	environ := []string{"CODEX_HOME=/home/me/.codex-side", "AGENT_BROWSER_SESSION=hat-side", "PATH=/usr/bin", "OPENAI_API_KEY=made-up"}

	call := callFrom(args, environ)

	want := Call{
		Args:           args,
		Env:            map[string]string{"CODEX_HOME": "/home/me/.codex-side", "AGENT_BROWSER_SESSION": "hat-side"},
		Config:         map[string]any{"cli_auth_credentials_store": "file", "developer_instructions": "not \x7f TOML"},
		TakenLiterally: []string{"developer_instructions"},
	}
	if !reflect.DeepEqual(call, want) {
		t.Errorf("call = %+v\nwant   %+v", call, want)
	}
	if command := call.command(); !reflect.DeepEqual(command, []string{"resume", "--last"}) {
		t.Errorf("command = %q", command)
	}
}

func TestLoginSignsInAndStatusSaysWhetherItTook(t *testing.T) {
	home := t.TempDir()
	environ := []string{"CODEX_HOME=" + home}
	status := callFrom([]string{"-c", `cli_auth_credentials_store="file"`, "login", "status"}, environ)

	if code := answer("", status, io.Discard); code != 1 {
		t.Errorf("login status before a sign-in exited %d, want 1", code)
	}
	if code := answer("", callFrom([]string{"login"}, environ), io.Discard); code != 0 {
		t.Errorf("login exited %d", code)
	}
	if _, err := os.Stat(filepath.Join(home, "auth.json")); err != nil {
		t.Errorf("login left no sign-in file: %v", err)
	}
	if code := answer("", status, io.Discard); code != 0 {
		t.Errorf("login status after a sign-in exited %d, want 0", code)
	}
	if code := answer("", callFrom([]string{"resume"}, environ), io.Discard); code != ExitCode {
		t.Errorf("anything else exited %d, want %d", code, ExitCode)
	}
}

func TestReadCallsReturnsEveryStartInOrder(t *testing.T) {
	log := filepath.Join(t.TempDir(), "calls.jsonl")
	if calls, err := ReadCalls(log); err != nil || len(calls) != 0 {
		t.Fatalf("ReadCalls before any start = %v, %v", calls, err)
	}
	for _, args := range [][]string{{"login"}, {"resume", "--last"}} {
		if err := appendCall(log, callFrom(args, nil)); err != nil {
			t.Fatal(err)
		}
	}

	calls, err := ReadCalls(log)

	if err != nil || len(calls) != 2 || calls[0].Args[0] != "login" || calls[1].Args[0] != "resume" {
		t.Errorf("ReadCalls = %+v, %v", calls, err)
	}
}

func TestAnAbandonedSignInLeavesTheAccountSignedOut(t *testing.T) {
	environ := []string{"CODEX_HOME=" + t.TempDir()}

	if code := answer("sign-in-abandoned", callFrom([]string{"login"}, environ), io.Discard); code != 0 {
		t.Errorf("login exited %d", code)
	}
	if code := answer("sign-in-abandoned", callFrom([]string{"login", "status"}, environ), io.Discard); code != 1 {
		t.Errorf("login status after an abandoned sign-in exited %d, want 1", code)
	}
}
