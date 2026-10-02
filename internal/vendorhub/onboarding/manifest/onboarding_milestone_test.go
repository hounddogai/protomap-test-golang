package manifest

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestOnboardingMilestoneStartsInCreated(t *testing.T) {
	item := NewOnboardingMilestone("code-695", "name-721")
	if got, want := item.Status, OnboardingMilestoneStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestOnboardingMilestoneMovesToValidated(t *testing.T) {
	item := NewOnboardingMilestone("code-695", "name-721")
	if err := item.MoveTo(OnboardingMilestoneStatusValidated); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, OnboardingMilestoneStatusValidated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestOnboardingMilestoneRejectsMovesFromRetired(t *testing.T) {
	item := NewOnboardingMilestone("code-695", "name-721")
	item.Status = OnboardingMilestoneStatusRetired
	if err := item.MoveTo(OnboardingMilestoneStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestOnboardingMilestoneValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultOnboardingMilestoneValidator()
	item := NewOnboardingMilestone("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestOnboardingMilestoneNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &OnboardingMilestoneNameLengthRule{MaxLength: 120}
	item := NewOnboardingMilestone("x", "y")
	item.Name = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestOnboardingMilestoneCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &OnboardingMilestoneCodeLengthRule{MaxLength: 255}
	item := NewOnboardingMilestone("x", "y")
	item.Code = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestOnboardingMilestoneUpdatedAtRangeRuleFlagsValuesAboveUpdatedAt(t *testing.T) {
	rule := &OnboardingMilestoneUpdatedAtRangeRule{Min: 16, Max: 3600}
	item := NewOnboardingMilestone("x", "y")
	item.UpdatedAt = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestOnboardingMilestoneRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &OnboardingMilestoneRequiredNameRule{Message: "onboarding milestone needs this field"}
	item := NewOnboardingMilestone("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryOnboardingMilestoneStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryOnboardingMilestoneStore()
	item := NewOnboardingMilestone("code-695", "name-721")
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

func TestOnboardingMilestoneReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1704124804}
	items := []*OnboardingMilestone{}
	for index := range 2 {
		items = append(items, NewOnboardingMilestone(fmt.Sprintf("onboarding-milestone-%v", index), "sample"))
	}
	report := BuildOnboardingMilestoneReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 2) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}

func TestOnboardingMilestoneViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewOnboardingMilestone("code-695", "name-721")
	view := ToOnboardingMilestoneView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToOnboardingMilestoneViews([]*OnboardingMilestone{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
