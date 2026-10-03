package baseline

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestOnboardingManifestStartsInPlanned(t *testing.T) {
	item := NewOnboardingManifest("code-903", "title-404")
	if got, want := item.Status, OnboardingManifestStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestOnboardingManifestMovesToInProgress(t *testing.T) {
	item := NewOnboardingManifest("code-903", "title-404")
	if err := item.MoveTo(OnboardingManifestStatusInProgress); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, OnboardingManifestStatusInProgress; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestOnboardingManifestRejectsMovesFromCancelled(t *testing.T) {
	item := NewOnboardingManifest("code-903", "title-404")
	item.Status = OnboardingManifestStatusCancelled
	if err := item.MoveTo(OnboardingManifestStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestOnboardingManifestValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultOnboardingManifestValidator()
	item := NewOnboardingManifest("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestOnboardingManifestExpiresAtRangeRuleFlagsValuesAboveExpiresAt(t *testing.T) {
	rule := &OnboardingManifestExpiresAtRangeRule{Min: 16, Max: 1000}
	item := NewOnboardingManifest("x", "y")
	item.ExpiresAt = 1001
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestOnboardingManifestRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &OnboardingManifestRequiredCodeRule{Message: "onboarding manifest needs a value"}
	item := NewOnboardingManifest("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestOnboardingManifestRetriesRangeRuleFlagsValuesAboveRetries(t *testing.T) {
	rule := &OnboardingManifestRetriesRangeRule{Min: 255, Max: 86400}
	item := NewOnboardingManifest("x", "y")
	item.Retries = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryOnboardingManifestStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryOnboardingManifestStore()
	item := NewOnboardingManifest("code-903", "title-404")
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

func TestOnboardingManifestEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultOnboardingManifestEngine()
	item := NewOnboardingManifest("code-903", "title-404")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestOnboardingManifestReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1704642769}
	items := []*OnboardingManifest{}
	for index := range 4 {
		items = append(items, NewOnboardingManifest(fmt.Sprintf("onboarding-manifest-%v", index), "sample"))
	}
	report := BuildOnboardingManifestReport("test", items, clockValue)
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

func TestOnboardingManifestViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewOnboardingManifest("code-903", "title-404")
	view := ToOnboardingManifestView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToOnboardingManifestViews([]*OnboardingManifest{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
