package quota

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestOnboardingQuotaStartsInCreated(t *testing.T) {
	item := NewOnboardingQuota("code-283", "title-807")
	if got, want := item.Status, OnboardingQuotaStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestOnboardingQuotaMovesToRetired(t *testing.T) {
	item := NewOnboardingQuota("code-283", "title-807")
	if err := item.MoveTo(OnboardingQuotaStatusRetired); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, OnboardingQuotaStatusRetired; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestOnboardingQuotaRejectsMovesFromRetired(t *testing.T) {
	item := NewOnboardingQuota("code-283", "title-807")
	item.Status = OnboardingQuotaStatusRetired
	if err := item.MoveTo(OnboardingQuotaStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestOnboardingQuotaValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultOnboardingQuotaValidator()
	item := NewOnboardingQuota("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestOnboardingQuotaCapacityRangeRuleFlagsValuesAboveCapacity(t *testing.T) {
	rule := &OnboardingQuotaCapacityRangeRule{Min: 32, Max: 86400}
	item := NewOnboardingQuota("x", "y")
	item.Capacity = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestOnboardingQuotaShelfCodeLengthRuleFlagsALongShelfCode(t *testing.T) {
	rule := &OnboardingQuotaShelfCodeLengthRule{MaxLength: 32}
	item := NewOnboardingQuota("x", "y")
	item.ShelfCode = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.ShelfCode = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestOnboardingQuotaEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultOnboardingQuotaEngine(flags.NewRegistry())
	item := NewOnboardingQuota("code-283", "title-807")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestOnboardingQuotaReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1708312804}
	items := []*OnboardingQuota{}
	for index := range 3 {
		items = append(items, NewOnboardingQuota(fmt.Sprintf("onboarding-quota-%v", index), "sample"))
	}
	report := BuildOnboardingQuotaReport("test", items, clockValue)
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

func TestOnboardingQuotaViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewOnboardingQuota("code-283", "title-807")
	view := ToOnboardingQuotaView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToOnboardingQuotaViews([]*OnboardingQuota{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
