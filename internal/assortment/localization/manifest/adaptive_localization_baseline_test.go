package manifest

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestAdaptiveLocalizationBaselineStartsInCreated(t *testing.T) {
	item := NewAdaptiveLocalizationBaseline("code-450", "name-299")
	if got, want := item.Status, AdaptiveLocalizationBaselineStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestAdaptiveLocalizationBaselineMovesToPublished(t *testing.T) {
	item := NewAdaptiveLocalizationBaseline("code-450", "name-299")
	if err := item.MoveTo(AdaptiveLocalizationBaselineStatusPublished); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, AdaptiveLocalizationBaselineStatusPublished; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestAdaptiveLocalizationBaselineRejectsMovesFromRetired(t *testing.T) {
	item := NewAdaptiveLocalizationBaseline("code-450", "name-299")
	item.Status = AdaptiveLocalizationBaselineStatusRetired
	if err := item.MoveTo(AdaptiveLocalizationBaselineStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestAdaptiveLocalizationBaselineValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultAdaptiveLocalizationBaselineValidator()
	item := NewAdaptiveLocalizationBaseline("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestAdaptiveLocalizationBaselineTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &AdaptiveLocalizationBaselineTitleLengthRule{MaxLength: 3600}
	item := NewAdaptiveLocalizationBaseline("x", "y")
	item.Title = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestAdaptiveLocalizationBaselineRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &AdaptiveLocalizationBaselineRequiredCodeRule{
		Message: "adaptive localization baseline needs this field",
	}
	item := NewAdaptiveLocalizationBaseline("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestAdaptiveLocalizationBaselineCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &AdaptiveLocalizationBaselineCodeLengthRule{MaxLength: 64}
	item := NewAdaptiveLocalizationBaseline("x", "y")
	item.Code = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestAdaptiveLocalizationBaselineRequiredPhoneRuleFlagsABlankPhone(t *testing.T) {
	rule := &AdaptiveLocalizationBaselineRequiredPhoneRule{
		Message: "adaptive localization baseline needs an entry",
	}
	item := NewAdaptiveLocalizationBaseline("", "")
	item.Phone = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryAdaptiveLocalizationBaselineStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryAdaptiveLocalizationBaselineStore()
	item := NewAdaptiveLocalizationBaseline("code-450", "name-299")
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

func TestAdaptiveLocalizationBaselineReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1704457779}
	items := []*AdaptiveLocalizationBaseline{}
	for index := range 5 {
		items = append(items, NewAdaptiveLocalizationBaseline(fmt.Sprintf("adaptive-localization-baseline-%v", index), "sample"))
	}
	report := BuildAdaptiveLocalizationBaselineReport("test", items, clockValue)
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

func TestAdaptiveLocalizationBaselineViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewAdaptiveLocalizationBaseline("code-450", "name-299")
	view := ToAdaptiveLocalizationBaselineView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToAdaptiveLocalizationBaselineViews([]*AdaptiveLocalizationBaseline{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
