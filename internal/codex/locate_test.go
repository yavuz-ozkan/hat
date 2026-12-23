package codex

import (
	"strings"
	"testing"
)

func TestLocateSaysHowToInstallAMissingCodex(t *testing.T) {
	t.Setenv("PATH", t.TempDir())

	_, err := locate()

	if err == nil || !strings.HasPrefix(err.Error(), "couldn't find Codex (") || !strings.HasSuffix(err.Error(), "Install it with npm install -g @openai/codex, then run hat again") {
		t.Errorf("locate = %v", err)
	}
}
