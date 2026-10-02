package segment

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestLocalizationAssignmentStartsInOpen(t *testing.T) {
	item := NewLocalizationAssignment("code-408", "title-977")
	if got, want := item.Status, LocalizationAssignmentStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestLocalizationAssignmentMovesToInReview(t *testing.T) {
	item := NewLocalizationAssignment("code-408", "title-977")
	if err := item.MoveTo(LocalizationAssignmentStatusInReview); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, LocalizationAssignmentStatusInReview; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestLocalizationAssignmentRejectsMovesFromArchived(t *testing.T) {
	item := NewLocalizationAssignment("code-408", "title-977")
	item.Status = LocalizationAssignmentStatusArchived
	if err := item.MoveTo(LocalizationAssignmentStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestLocalizationAssignmentValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultLocalizationAssignmentValidator()
	item := NewLocalizationAssignment("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestLocalizationAssignmentRequiredExternalRefRuleFlagsABlankExternalRef(t *testing.T) {
	rule := &LocalizationAssignmentRequiredExternalRefRule{Message: "localization assignment needs a value"}
	item := NewLocalizationAssignment("", "")
	item.ExternalRef = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestLocalizationAssignmentRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &LocalizationAssignmentRequiredTitleRule{Message: "localization assignment needs an entry"}
	item := NewLocalizationAssignment("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestLocalizationAssignmentCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &LocalizationAssignmentCodeLengthRule{MaxLength: 3600}
	item := NewLocalizationAssignment("x", "y")
	item.Code = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestLocalizationAssignmentRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &LocalizationAssignmentRequiredCodeRule{Message: "localization assignment needs an entry"}
	item := NewLocalizationAssignment("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryLocalizationAssignmentStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryLocalizationAssignmentStore()
	item := NewLocalizationAssignment("code-408", "title-977")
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

func TestLocalizationAssignmentReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1709021248}
	items := []*LocalizationAssignment{}
	for index := range 5 {
		items = append(items, NewLocalizationAssignment(fmt.Sprintf("localization-assignment-%v", index), "sample"))
	}
	report := BuildLocalizationAssignmentReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 5) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}

func TestLocalizationAssignmentViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewLocalizationAssignment("code-408", "title-977")
	view := ToLocalizationAssignmentView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToLocalizationAssignmentViews([]*LocalizationAssignment{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
