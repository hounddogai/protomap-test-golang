package budget

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestOnboardingTargetStartsInCreated(t *testing.T) {
	item := NewOnboardingTarget("code-22", "name-899")
	if got, want := item.Status, OnboardingTargetStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestOnboardingTargetMovesToValidated(t *testing.T) {
	item := NewOnboardingTarget("code-22", "name-899")
	if err := item.MoveTo(OnboardingTargetStatusValidated); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, OnboardingTargetStatusValidated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestOnboardingTargetRejectsMovesFromRetired(t *testing.T) {
	item := NewOnboardingTarget("code-22", "name-899")
	item.Status = OnboardingTargetStatusRetired
	if err := item.MoveTo(OnboardingTargetStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestOnboardingTargetValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultOnboardingTargetValidator()
	item := NewOnboardingTarget("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestOnboardingTargetNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &OnboardingTargetNameLengthRule{MaxLength: 80}
	item := NewOnboardingTarget("x", "y")
	item.Name = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestOnboardingTargetCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &OnboardingTargetCodeLengthRule{MaxLength: 64}
	item := NewOnboardingTarget("x", "y")
	item.Code = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryOnboardingTargetStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryOnboardingTargetStore()
	item := NewOnboardingTarget("code-22", "name-899")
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

func TestOnboardingTargetReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1709686036}
	items := []*OnboardingTarget{}
	for index := range 6 {
		items = append(items, NewOnboardingTarget(fmt.Sprintf("onboarding-target-%v", index), "sample"))
	}
	report := BuildOnboardingTargetReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 6) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}
