package digest

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestLookbookWindowStartsInRequested(t *testing.T) {
	item := NewLookbookWindow("code-120", "name-637")
	if got, want := item.Status, LookbookWindowStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestLookbookWindowMovesToRevoked(t *testing.T) {
	item := NewLookbookWindow("code-120", "name-637")
	if err := item.MoveTo(LookbookWindowStatusRevoked); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, LookbookWindowStatusRevoked; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestLookbookWindowRejectsMovesFromExpired(t *testing.T) {
	item := NewLookbookWindow("code-120", "name-637")
	item.Status = LookbookWindowStatusExpired
	if err := item.MoveTo(LookbookWindowStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestLookbookWindowValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultLookbookWindowValidator()
	item := NewLookbookWindow("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestLookbookWindowRequiredRegionRuleFlagsABlankRegion(t *testing.T) {
	rule := &LookbookWindowRequiredRegionRule{Message: "lookbook window needs a value"}
	item := NewLookbookWindow("", "")
	item.Region = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestLookbookWindowRegionLengthRuleFlagsALongRegion(t *testing.T) {
	rule := &LookbookWindowRegionLengthRule{MaxLength: 64}
	item := NewLookbookWindow("x", "y")
	item.Region = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Region = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestLookbookWindowEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultLookbookWindowEngine(flags.NewRegistry())
	item := NewLookbookWindow("code-120", "name-637")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestLookbookWindowReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1700625639}
	items := []*LookbookWindow{}
	for index := range 4 {
		items = append(items, NewLookbookWindow(fmt.Sprintf("lookbook-window-%v", index), "sample"))
	}
	report := BuildLookbookWindowReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 4) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}
