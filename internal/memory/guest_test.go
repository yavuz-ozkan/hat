package memory

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// storeIn is a project's notes under a new projects folder.
func storeIn(t *testing.T) Store {
	t.Helper()
	return Host{ProjectsDir: filepath.Join(t.TempDir(), "projects")}.StoreFor(t.TempDir())
}

func writeIndex(t *testing.T, s Store, index string) {
	t.Helper()
	dir, _ := s.Dir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "MEMORY.md"), []byte(index), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestOpenForGuestCreatesAnEmptyFolderForAProjectWithNoNotes(t *testing.T) {
	store := storeIn(t)
	dir, _ := store.Dir()

	briefing, err := store.OpenForGuest("guest")

	if err != nil || briefing.Dir != dir || briefing.Index != "" || briefing.IndexSize() != 0 {
		t.Fatalf("OpenForGuest = %+v, %v, want an empty index in %s", briefing, err, dir)
	}
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 0 {
		t.Errorf("the notes folder holds %v (%v), want it there and empty", entries, err)
	}
	if info, err := os.Stat(dir); err != nil || runtime.GOOS != "windows" && info.Mode().Perm() != 0o700 {
		t.Errorf("the notes folder is %v (%v), want it readable only by its owner", info.Mode(), err)
	}
	if !strings.HasSuffix(briefing.WithIndex(), "\n## MEMORY.md as this session started\nThere are no notes yet.") {
		t.Errorf("WithIndex ends %q", briefing.WithIndex())
	}
}

func TestOpenForGuestLeavesTheNotesItFindsAsTheyAre(t *testing.T) {
	store := storeIn(t)
	index := "- [A note](a-note.md) - when it matters\r\n\n  not a list line\n"
	writeIndex(t, store, index)
	dir, _ := store.Dir()

	briefing, err := store.OpenForGuest("guest")

	if err != nil || briefing.Index != index || briefing.IndexSize() != len(index) {
		t.Fatalf("OpenForGuest = %+v, %v", briefing, err)
	}
	if onDisk, err := os.ReadFile(filepath.Join(dir, "MEMORY.md")); err != nil || string(onDisk) != index {
		t.Errorf("MEMORY.md is now %q (%v)", onDisk, err)
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 1 {
		t.Errorf("hat left %v in the notes folder", entries)
	}
}

func TestWithIndexIsTheRulesThenTheIndexByteForByte(t *testing.T) {
	store := storeIn(t)
	index := "- [A note](a-note.md) - 100% of the time, %s and %[1]s included\n"
	writeIndex(t, store, index)
	dir, _ := store.Dir()

	briefing, err := store.OpenForGuest("some-tool")
	if err != nil {
		t.Fatal(err)
	}

	rules, handed, found := strings.Cut(briefing.WithIndex(), "\n## MEMORY.md as this session started\n")
	if !found || handed != index {
		t.Errorf("the index handed over is %q, want %q", handed, index)
	}
	for _, want := range []string{"# Shared memory\nYou have a persistent memory for this project", "It is the folder " + dir + ". Each note is one markdown file there.", "\n  source: some-tool\n---\n", "If a save fails, say so instead of saying the note was saved.\n"} {
		if !strings.Contains(rules+"\n", want) {
			t.Errorf("the rules are missing %q:\n%s", want, rules)
		}
	}
	if strings.Contains(rules, "%!") || strings.Contains(rules, "%[") {
		t.Errorf("the rules still hold a placeholder:\n%s", rules)
	}
}

func TestPointingAtIndexHasTheRulesAndNotTheIndex(t *testing.T) {
	store := storeIn(t)
	writeIndex(t, store, "- [A note](a-note.md) - when it matters\n")
	dir, _ := store.Dir()

	briefing, err := store.OpenForGuest("guest")
	if err != nil {
		t.Fatal(err)
	}

	pointing := briefing.PointingAtIndex()
	if strings.Contains(pointing, "a-note.md") || !strings.Contains(pointing, "It is the folder "+dir+". ") || !strings.Contains(pointing, "Read MEMORY.md in that folder yourself before you answer the first question.") {
		t.Errorf("PointingAtIndex = %q", pointing)
	}
}

func TestOpenForGuestSaysSoWhenHatCantFollowClaudesFolderName(t *testing.T) {
	_, err := Store{}.OpenForGuest("guest")

	if !errors.Is(err, ErrFolderUnknown) {
		t.Errorf("OpenForGuest = %v, want ErrFolderUnknown", err)
	}
}

func TestOpenForGuestSaysSoWhenTheFolderCantBeMade(t *testing.T) {
	blocked := filepath.Join(t.TempDir(), "projects")
	if err := os.WriteFile(blocked, []byte("a file where the projects folder would go"), 0o644); err != nil {
		t.Fatal(err)
	}

	_, err := Host{ProjectsDir: blocked}.StoreFor(t.TempDir()).OpenForGuest("guest")

	if err == nil || !strings.HasPrefix(err.Error(), "this project's memory folder couldn't be created (") {
		t.Errorf("OpenForGuest = %v", err)
	}
}
