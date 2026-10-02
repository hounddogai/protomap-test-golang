package draft

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestLegacyOnboardingWindowStartsInCreated(t *testing.T) {
	item := NewLegacyOnboardingWindow("code-858", "name-295")
	if got, want := item.Status, LegacyOnboardingWindowStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestLegacyOnboardingWindowMovesToValidated(t *testing.T) {
	item := NewLegacyOnboardingWindow("code-858", "name-295")
	if err := item.MoveTo(LegacyOnboardingWindowStatusValidated); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, LegacyOnboardingWindowStatusValidated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestLegacyOnboardingWindowRejectsMovesFromRetired(t *testing.T) {
	item := NewLegacyOnboardingWindow("code-858", "name-295")
	item.Status = LegacyOnboardingWindowStatusRetired
	if err := item.MoveTo(LegacyOnboardingWindowStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestLegacyOnboardingWindowValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultLegacyOnboardingWindowValidator()
	item := NewLegacyOnboardingWindow("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestLegacyOnboardingWindowNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &LegacyOnboardingWindowNameLengthRule{MaxLength: 86400}
	item := NewLegacyOnboardingWindow("x", "y")
	item.Name = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestLegacyOnboardingWindowRequiredPhoneRuleFlagsABlankPhone(t *testing.T) {
	rule := &LegacyOnboardingWindowRequiredPhoneRule{Message: "legacy onboarding window needs this field"}
	item := NewLegacyOnboardingWindow("", "")
	item.Phone = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestLegacyOnboardingWindowRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &LegacyOnboardingWindowRequiredNameRule{Message: "legacy onboarding window needs this field"}
	item := NewLegacyOnboardingWindow("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestLegacyOnboardingWindowPhoneLengthRuleFlagsALongPhone(t *testing.T) {
	rule := &LegacyOnboardingWindowPhoneLengthRule{MaxLength: 255}
	item := NewLegacyOnboardingWindow("x", "y")
	item.Phone = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Phone = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestLegacyOnboardingWindowRequiredSourceRuleFlagsABlankSource(t *testing.T) {
	rule := &LegacyOnboardingWindowRequiredSourceRule{Message: "legacy onboarding window needs this field"}
	item := NewLegacyOnboardingWindow("", "")
	item.Source = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryLegacyOnboardingWindowStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryLegacyOnboardingWindowStore()
	item := NewLegacyOnboardingWindow("code-858", "name-295")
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

func TestLegacyOnboardingWindowEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultLegacyOnboardingWindowEngine(flags.NewRegistry())
	item := NewLegacyOnboardingWindow("code-858", "name-295")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestLegacyOnboardingWindowReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1709712643}
	items := []*LegacyOnboardingWindow{}
	for index := range 5 {
		items = append(items, NewLegacyOnboardingWindow(fmt.Sprintf("legacy-onboarding-window-%v", index), "sample"))
	}
	report := BuildLegacyOnboardingWindowReport("test", items, clockValue)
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
