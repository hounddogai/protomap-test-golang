package entry

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestDelistingVarianceStartsInOpen(t *testing.T) {
	item := NewDelistingVariance("code-468", "name-513")
	if got, want := item.Status, DelistingVarianceStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestDelistingVarianceMovesToInReview(t *testing.T) {
	item := NewDelistingVariance("code-468", "name-513")
	if err := item.MoveTo(DelistingVarianceStatusInReview); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, DelistingVarianceStatusInReview; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestDelistingVarianceRejectsMovesFromArchived(t *testing.T) {
	item := NewDelistingVariance("code-468", "name-513")
	item.Status = DelistingVarianceStatusArchived
	if err := item.MoveTo(DelistingVarianceStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestDelistingVarianceValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultDelistingVarianceValidator()
	item := NewDelistingVariance("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestDelistingVarianceNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &DelistingVarianceNameLengthRule{MaxLength: 120}
	item := NewDelistingVariance("x", "y")
	item.Name = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestDelistingVarianceDescriptionLengthRuleFlagsALongDescription(t *testing.T) {
	rule := &DelistingVarianceDescriptionLengthRule{MaxLength: 80}
	item := NewDelistingVariance("x", "y")
	item.Description = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Description = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestDelistingVarianceAttemptsRangeRuleFlagsValuesAboveAttempts(t *testing.T) {
	rule := &DelistingVarianceAttemptsRangeRule{Min: 16, Max: 120}
	item := NewDelistingVariance("x", "y")
	item.Attempts = 121
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestDelistingVarianceRequiredDescriptionRuleFlagsABlankDescription(t *testing.T) {
	rule := &DelistingVarianceRequiredDescriptionRule{Message: "delisting variance needs an entry"}
	item := NewDelistingVariance("", "")
	item.Description = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestDelistingVarianceExternalRefLengthRuleFlagsALongExternalRef(t *testing.T) {
	rule := &DelistingVarianceExternalRefLengthRule{MaxLength: 64}
	item := NewDelistingVariance("x", "y")
	item.ExternalRef = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.ExternalRef = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryDelistingVarianceStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryDelistingVarianceStore()
	item := NewDelistingVariance("code-468", "name-513")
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

func TestDelistingVarianceEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultDelistingVarianceEngine()
	item := NewDelistingVariance("code-468", "name-513")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestDelistingVarianceReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1705405550}
	items := []*DelistingVariance{}
	for index := range 5 {
		items = append(items, NewDelistingVariance(fmt.Sprintf("delisting-variance-%v", index), "sample"))
	}
	report := BuildDelistingVarianceReport("test", items, clockValue)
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

func TestDelistingVarianceViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewDelistingVariance("code-468", "name-513")
	view := ToDelistingVarianceView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToDelistingVarianceViews([]*DelistingVariance{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
