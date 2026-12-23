package codex

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/yavuz-ozkan/hat/internal/layout"
	"github.com/yavuz-ozkan/hat/internal/memory"
)

func testLayout(t *testing.T) layout.Layout {
	t.Helper()
	home := t.TempDir()
	return layout.ForHome(home, layout.UserDirs{Config: filepath.Join(home, "config"), Cache: filepath.Join(home, "cache")})
}

// projectNotes is the notes of a project, holding index when it isn't empty.
func projectNotes(t *testing.T, index string) (store memory.Store, dir string) {
	t.Helper()
	store = memory.Host{ProjectsDir: filepath.Join(t.TempDir(), "projects")}.StoreFor(t.TempDir())
	dir, _ = store.Dir()
	if index == "" {
		return store, dir
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "MEMORY.md"), []byte(index), 0o644); err != nil {
		t.Fatal(err)
	}
	return store, dir
}

func TestAccountsLiveBesidePlainCodexAndStartThroughCodexHome(t *testing.T) {
	l := testLayout(t)

	home := New(l).Home

	if home.Main != filepath.Join(l.Home, ".codex") || home.AccountDir("side") != filepath.Join(l.Home, ".codex-side") || home.EnvVar != "CODEX_HOME" || home.SignInFile != "auth.json" {
		t.Errorf("Home = %+v", home)
	}
}

func TestEverySignInStepKeepsTheSignInInTheAccountsFolder(t *testing.T) {
	steps := New(testLayout(t)).SignInSteps

	want := [][]string{
		{"-c", `cli_auth_credentials_store="file"`, "login"},
		{"-c", `cli_auth_credentials_store="file"`, "login", "status"},
	}
	if !slices.EqualFunc(steps, want, slices.Equal[[]string]) {
		t.Errorf("SignInSteps = %q, want %q", steps, want)
	}
}

func TestHandoffsOfferTheWholeIndexThenOnlyWhereItIs(t *testing.T) {
	index := strings.Repeat("- [A note](a-note.md) - when it matters\n", 100)
	store, dir := projectNotes(t, index)

	offers := handoffs(store)

	if len(offers) != 2 {
		t.Fatalf("offers = %+v, want two", offers)
	}
	grant := "sandbox_workspace_write.writable_roots=[" + tomlString(dir) + "]"
	for i, offer := range offers {
		if len(offer.Args) != 6 || !slices.Equal(offer.Args[:3], []string{"-c", `cli_auth_credentials_store="file"`, "-c"}) || !strings.HasPrefix(offer.Args[3], `developer_instructions="# Shared memory\n`) || !slices.Equal(offer.Args[4:], []string{"-c", grant}) {
			t.Errorf("offer %d has the arguments %q", i, offer.Args)
		}
	}
	if whole, pointing := offers[0], offers[1]; !strings.Contains(whole.Args[3], "a-note.md") || whole.Note != "" || strings.Contains(pointing.Args[3], "a-note.md") {
		t.Errorf("the first offer should carry the index without a note, and the second leave it out: %q, %q", whole.Note, pointing.Args[3])
	}
	wantNote := "this project's memory index is 4 KB, too long to hand to Codex on a command line, so Codex was told where it is and reads it itself, which costs it a few extra steps per question. Trimming MEMORY.md in " + dir + " brings it back."
	if offers[1].Note != wantNote {
		t.Errorf("the second offer's note is %q, want %q", offers[1].Note, wantNote)
	}
}

func TestHandoffsStartWithoutMemoryWhereHatCantFindTheNotes(t *testing.T) {
	offers := handoffs(memory.Store{})

	want := "this folder's path is too long for hat to work out where Claude keeps its memory, so this Codex session starts without the shared memory."
	if len(offers) != 1 || !slices.Equal(offers[0].Args, []string{"-c", `cli_auth_credentials_store="file"`}) || offers[0].Note != want {
		t.Errorf("offers = %+v", offers)
	}
}

func TestTomlStringHoldsAnyTextInOneBasicString(t *testing.T) {
	texts := []string{
		"plain",
		"three ''' single and three \"\"\" double quotes",
		`C:\dev\git\hat and a trailing \`,
		"a & b | c > d < e %PATH% $(x)",
		"line one\nline two\r\ntab\there",
		"bell \a escape \x1b delete \x7f",
		"ığüşöç 日本語 🧢 and line separators \u2028 \u2029",
		"",
	}
	for _, text := range texts {
		encoded := tomlString(text)

		for i := 0; i < len(encoded); i++ {
			if encoded[i] < 0x20 || encoded[i] == 0x7f {
				t.Errorf("tomlString(%q) holds the bare control character %#x, which TOML refuses", text, encoded[i])
			}
		}
		if strings.Contains(encoded, `\u0026`) || strings.Contains(encoded, `\u003c`) {
			t.Errorf("tomlString(%q) = %s, want & and < left as they are", text, encoded)
		}
		// Every escape tomlString writes means the same in JSON and TOML.
		var decoded string
		if err := json.Unmarshal([]byte(encoded), &decoded); err != nil || decoded != text {
			t.Errorf("tomlString(%q) = %s, which reads back as %q (%v)", text, encoded, decoded, err)
		}
	}
}

func TestTomlStringTurnsBytesThatAreNotTextIntoTheReplacementCharacter(t *testing.T) {
	encoded := tomlString("caf\xe9 in Latin-1")

	var decoded string
	if err := json.Unmarshal([]byte(encoded), &decoded); err != nil || decoded != "caf\ufffd in Latin-1" {
		t.Errorf("tomlString = %s, which reads back as %q (%v)", encoded, decoded, err)
	}
}
