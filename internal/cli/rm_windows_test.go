package cli

import (
	"os"
	"testing"
)

func TestRemoveKeepsTheFolderHatsWhenTheLastStepFails(t *testing.T) {
	h := newHarness(t)
	work := h.created(t, "work")
	if err := h.app.prepare(work); err != nil {
		t.Fatal(err)
	}
	// Windows won't delete a folder that is some process's current folder,
	// so everything inside goes and only the final removal fails.
	t.Chdir(work.Dir)

	if code := h.app.Run([]string{"rm", "work"}); code != exitFailed {
		t.Fatalf("exit %d, stderr %q", code, h.err)
	}

	if !h.madeByHat(t, "work") {
		t.Fatal("the folder no longer counts as hat's, so rm can't be retried")
	}
	if err := os.Chdir(os.TempDir()); err != nil {
		t.Fatal(err)
	}
	h.err.Reset()
	if code := h.app.Run([]string{"rm", "work"}); code != exitOK {
		t.Errorf("second rm: exit %d, stderr %q", code, h.err)
	}
}
