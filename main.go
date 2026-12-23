package main

import (
	"cmp"
	"fmt"
	"os"
	"runtime"
	"runtime/debug"
	"strings"

	"github.com/yavuz-ozkan/hat/internal/account"
	"github.com/yavuz-ozkan/hat/internal/claude"
	"github.com/yavuz-ozkan/hat/internal/cli"
	"github.com/yavuz-ozkan/hat/internal/codex"
	"github.com/yavuz-ozkan/hat/internal/layout"
	"github.com/yavuz-ozkan/hat/internal/terminal"
	"github.com/yavuz-ozkan/hat/internal/tool"
	"github.com/yavuz-ozkan/hat/internal/upgrade"
	"github.com/yavuz-ozkan/hat/internal/usage"
)

// version is set at release time with -ldflags "-X main.version=1.2.3".
var version string

// versionOf is the version this build reports. A build made with go install
// has no -ldflags, but Go records the module version it fetched.
func versionOf(ldflagsVersion, moduleVersion string) string {
	if ldflagsVersion != "" {
		return ldflagsVersion
	}
	if moduleVersion == "" || moduleVersion == "(devel)" {
		return "dev"
	}
	return strings.TrimPrefix(moduleVersion, "v")
}

func moduleVersion() string {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return ""
	}
	return info.Main.Version
}

func main() {
	switch cli.HandlingFor(runtime.GOOS, os.Args[1:]) {
	case cli.RefuseUnsupported:
		fmt.Fprintf(os.Stderr, "hat: %s.\n", cli.MacOSUnsupported)
		os.Exit(1)
	case cli.StatusLineOnly:
		os.Exit(cli.StatusLineWithoutRecording(os.Stdin, os.Stdout, os.Stderr, os.Args[2:]))
	}
	l, err := layout.Current()
	if err != nil && len(os.Args) > 1 && os.Args[1] == "statusline" {
		os.Exit(cli.StatusLineWithoutRecording(os.Stdin, os.Stdout, os.Stderr, os.Args[2:]))
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "hat: couldn't find your home, settings, or cache folder: %v. Check that HOME (USERPROFILE on Windows) is set\n", err)
		os.Exit(1)
	}
	if exe, err := upgrade.InstalledPath(); err == nil {
		upgrade.RemoveReplacedWindowsBinaries(exe)
	}
	// The only place that lists the tools. The order is the order of prompts
	// and listings.
	tools := []tool.Tool{claude.New(l), codex.New(l)}
	app := cli.App{
		Layout:        l,
		Accounts:      account.Directory{Tools: tools},
		Memory:        claude.MemoryHost(l),
		In:            os.Stdin,
		CanAsk:        terminal.SomeoneIsTyping(),
		Out:           os.Stdout,
		Err:           os.Stderr,
		Version:       versionOf(version, moduleVersion()),
		Releases:      upgrade.ReleasesAt(cmp.Or(os.Getenv("HAT_RELEASES_URL"), upgrade.DefaultReleasesURL)),
		InstalledPath: upgrade.InstalledPath,
		LiveUsage:     usage.LiveChecker(),
		RenewSignIn:   claude.RenewSignIn,
	}
	os.Exit(app.Run(os.Args[1:]))
}
