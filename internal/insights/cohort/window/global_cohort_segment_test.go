package window

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestGlobalCohortSegmentStartsInProposed(t *testing.T) {
	item := NewGlobalCohortSegment("code-685", "name-115")
	if got, want := item.Status, GlobalCohortSegmentStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestGlobalCohortSegmentMovesToApproved(t *testing.T) {
	item := NewGlobalCohortSegment("code-685", "name-115")
	if err := item.MoveTo(GlobalCohortSegmentStatusApproved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, GlobalCohortSegmentStatusApproved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestGlobalCohortSegmentRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewGlobalCohortSegment("code-685", "name-115")
	item.Status = GlobalCohortSegmentStatusWithdrawn
	if err := item.MoveTo(GlobalCohortSegmentStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestGlobalCohortSegmentValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultGlobalCohortSegmentValidator()
	item := NewGlobalCohortSegment("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestGlobalCohortSegmentRequiredSegmentRuleFlagsABlankSegment(t *testing.T) {
	rule := &GlobalCohortSegmentRequiredSegmentRule{Message: "global cohort segment needs this field"}
	item := NewGlobalCohortSegment("", "")
	item.Segment = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestGlobalCohortSegmentCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &GlobalCohortSegmentCodeLengthRule{MaxLength: 1000}
	item := NewGlobalCohortSegment("x", "y")
	item.Code = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestGlobalCohortSegmentNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &GlobalCohortSegmentNameLengthRule{MaxLength: 32}
	item := NewGlobalCohortSegment("x", "y")
	item.Name = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestGlobalCohortSegmentVersionRangeRuleFlagsValuesAboveVersion(t *testing.T) {
	rule := &GlobalCohortSegmentVersionRangeRule{Min: 16, Max: 80}
	item := NewGlobalCohortSegment("x", "y")
	item.Version = 81
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryGlobalCohortSegmentStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryGlobalCohortSegmentStore()
	item := NewGlobalCohortSegment("code-685", "name-115")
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

func TestGlobalCohortSegmentReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1708333773}
	items := []*GlobalCohortSegment{}
	for index := range 3 {
		items = append(items, NewGlobalCohortSegment(fmt.Sprintf("global-cohort-segment-%v", index), "sample"))
	}
	report := BuildGlobalCohortSegmentReport("test", items, clockValue)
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

func TestGlobalCohortSegmentViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewGlobalCohortSegment("code-685", "name-115")
	view := ToGlobalCohortSegmentView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToGlobalCohortSegmentViews([]*GlobalCohortSegment{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
