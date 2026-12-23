package tool

import (
	"errors"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/yavuz-ozkan/hat/internal/run"
)

// tooLongForAnyCommandLine is past what both Windows and Linux start.
var tooLongForAnyCommandLine = strings.Repeat("x", 200_000)

func thisProgram(t *testing.T) run.Program {
	t.Helper()
	program, err := run.Direct(os.Args[0])
	if err != nil {
		t.Fatal(err)
	}
	return program
}

func TestChooseTakesTheFirstOfferTheCommandLineCanCarry(t *testing.T) {
	offers := []Handoff{
		{Args: []string{"--everything", tooLongForAnyCommandLine}},
		{Args: []string{"--less"}},
		{Args: []string{"--least"}},
	}

	got, err := Choose(thisProgram(t), offers, []string{"--resume"})

	if err != nil || len(got.Args) != 1 || got.Args[0] != "--less" {
		t.Errorf("Choose = %v, %v, want the first offer that fits", got.Args, err)
	}
}

func TestChooseSaysSoWhenThePersonsOwnArgumentsLeaveNoRoom(t *testing.T) {
	offers := []Handoff{{Args: []string{"--less"}}, {}}

	_, err := Choose(thisProgram(t), offers, []string{tooLongForAnyCommandLine})

	if !errors.Is(err, ErrArgumentsTooLong) {
		t.Errorf("Choose = %v, want ErrArgumentsTooLong", err)
	}
}

func TestNamedTakesOnlyAnExactID(t *testing.T) {
	tools := []Tool{{ID: "one"}, {ID: "other"}}

	if got, ok := Named(tools, "other"); !ok || got.ID != "other" {
		t.Errorf(`Named("other") = %q, %t`, got.ID, ok)
	}
	for _, answer := range []string{"o", "One", " one", ""} {
		if got, ok := Named(tools, answer); ok {
			t.Errorf("Named(%q) picked %q", answer, got.ID)
		}
	}
}

func TestShareableLeavesAlsoShareToTheToolItNamesItemsOf(t *testing.T) {
	also := []string{"my-skill-data"}
	takes := Tool{Shared: []string{"skills"}, TakesAlsoShare: true}
	doesNot := Tool{Shared: []string{"skills"}}

	if items, err := takes.Shareable(also); err != nil || !slices.Equal(items, []string{"skills", "my-skill-data"}) {
		t.Errorf("the tool alsoShare is for shares %q, %v", items, err)
	}
	if items, err := doesNot.Shareable(also); err != nil || !slices.Equal(items, []string{"skills"}) {
		t.Errorf("another tool shares %q, %v, want only its own list", items, err)
	}
}
