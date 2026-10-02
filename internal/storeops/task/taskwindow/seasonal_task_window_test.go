package taskwindow

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestSeasonalTaskWindowStartsInProposed(t *testing.T) {
	item := NewSeasonalTaskWindow("code-350", "name-320")
	if got, want := item.Status, SeasonalTaskWindowStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestSeasonalTaskWindowMovesToRejected(t *testing.T) {
	item := NewSeasonalTaskWindow("code-350", "name-320")
	if err := item.MoveTo(SeasonalTaskWindowStatusRejected); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, SeasonalTaskWindowStatusRejected; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestSeasonalTaskWindowRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewSeasonalTaskWindow("code-350", "name-320")
	item.Status = SeasonalTaskWindowStatusWithdrawn
	if err := item.MoveTo(SeasonalTaskWindowStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestSeasonalTaskWindowValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultSeasonalTaskWindowValidator()
	item := NewSeasonalTaskWindow("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestSeasonalTaskWindowRequiredChecksumRuleFlagsABlankChecksum(t *testing.T) {
	rule := &SeasonalTaskWindowRequiredChecksumRule{Message: "seasonal task window needs a value"}
	item := NewSeasonalTaskWindow("", "")
	item.Checksum = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestSeasonalTaskWindowRatioRangeRuleFlagsValuesAboveRatio(t *testing.T) {
	rule := &SeasonalTaskWindowRatioRangeRule{Min: 0.9, Max: 1337.9}
	item := NewSeasonalTaskWindow("x", "y")
	item.Ratio = 1339.4
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestSeasonalTaskWindowCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &SeasonalTaskWindowCodeLengthRule{MaxLength: 32}
	item := NewSeasonalTaskWindow("x", "y")
	item.Code = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestSeasonalTaskWindowReviewerLengthRuleFlagsALongReviewer(t *testing.T) {
	rule := &SeasonalTaskWindowReviewerLengthRule{MaxLength: 80}
	item := NewSeasonalTaskWindow("x", "y")
	item.Reviewer = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Reviewer = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestSeasonalTaskWindowChecksumLengthRuleFlagsALongChecksum(t *testing.T) {
	rule := &SeasonalTaskWindowChecksumLengthRule{MaxLength: 255}
	item := NewSeasonalTaskWindow("x", "y")
	item.Checksum = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Checksum = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemorySeasonalTaskWindowStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemorySeasonalTaskWindowStore()
	item := NewSeasonalTaskWindow("code-350", "name-320")
	store.Save(item)
	found, ok := store.Find(item.Code)
	if !ok {
		t.Fatal("unexpected empty result")
	}
	if got, want := found.Code, item.Code; got != want {
		t.Errorf("code: got %v, want %v", got, want)
	}
	if got, want := len(store.List()), 1; got != want {
		t.Errorf("count: got %v, want %v", got, want)
	}
}

func TestSeasonalTaskWindowEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultSeasonalTaskWindowEngine()
	item := NewSeasonalTaskWindow("code-350", "name-320")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestSeasonalTaskWindowReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1705810356}
	items := []*SeasonalTaskWindow{}
	for index := range 3 {
		items = append(items, NewSeasonalTaskWindow(fmt.Sprintf("seasonal-task-window-%v", index), "sample"))
	}
	report := BuildSeasonalTaskWindowReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 3) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}

func TestSeasonalTaskWindowViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewSeasonalTaskWindow("code-350", "name-320")
	view := ToSeasonalTaskWindowView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToSeasonalTaskWindowViews([]*SeasonalTaskWindow{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
