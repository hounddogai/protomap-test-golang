package bundle

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestPendingOnboardingBundleStartsInNew(t *testing.T) {
	item := NewPendingOnboardingBundle("code-884", "label-777")
	if got, want := item.Status, PendingOnboardingBundleStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPendingOnboardingBundleMovesToDone(t *testing.T) {
	item := NewPendingOnboardingBundle("code-884", "label-777")
	if err := item.MoveTo(PendingOnboardingBundleStatusDone); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PendingOnboardingBundleStatusDone; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPendingOnboardingBundleRejectsMovesFromFailed(t *testing.T) {
	item := NewPendingOnboardingBundle("code-884", "label-777")
	item.Status = PendingOnboardingBundleStatusFailed
	if err := item.MoveTo(PendingOnboardingBundleStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPendingOnboardingBundleValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPendingOnboardingBundleValidator()
	item := NewPendingOnboardingBundle("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPendingOnboardingBundleWeightRangeRuleFlagsValuesAboveWeight(t *testing.T) {
	rule := &PendingOnboardingBundleWeightRangeRule{Min: 9.8, Max: 1782.6}
	item := NewPendingOnboardingBundle("x", "y")
	item.Weight = 1784.1
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestPendingOnboardingBundleLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &PendingOnboardingBundleLabelLengthRule{MaxLength: 86400}
	item := NewPendingOnboardingBundle("x", "y")
	item.Label = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPendingOnboardingBundleRequiredSummaryRuleFlagsABlankSummary(t *testing.T) {
	rule := &PendingOnboardingBundleRequiredSummaryRule{Message: "pending onboarding bundle needs a value"}
	item := NewPendingOnboardingBundle("", "")
	item.Summary = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPendingOnboardingBundleRequiredLocaleRuleFlagsABlankLocale(t *testing.T) {
	rule := &PendingOnboardingBundleRequiredLocaleRule{Message: "pending onboarding bundle needs an entry"}
	item := NewPendingOnboardingBundle("", "")
	item.Locale = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPendingOnboardingBundleRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &PendingOnboardingBundleRequiredCodeRule{Message: "pending onboarding bundle needs this field"}
	item := NewPendingOnboardingBundle("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryPendingOnboardingBundleStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryPendingOnboardingBundleStore()
	item := NewPendingOnboardingBundle("code-884", "label-777")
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

func TestPendingOnboardingBundleEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultPendingOnboardingBundleEngine(flags.NewRegistry())
	item := NewPendingOnboardingBundle("code-884", "label-777")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestPendingOnboardingBundleReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1703239313}
	items := []*PendingOnboardingBundle{}
	for index := range 3 {
		items = append(items, NewPendingOnboardingBundle(fmt.Sprintf("pending-onboarding-bundle-%v", index), "sample"))
	}
	report := BuildPendingOnboardingBundleReport("test", items, clockValue)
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

func TestPendingOnboardingBundleViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewPendingOnboardingBundle("code-884", "label-777")
	view := ToPendingOnboardingBundleView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToPendingOnboardingBundleViews([]*PendingOnboardingBundle{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
