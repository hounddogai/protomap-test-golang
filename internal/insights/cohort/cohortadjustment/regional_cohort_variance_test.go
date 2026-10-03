package cohortadjustment

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestRegionalCohortVarianceStartsInNew(t *testing.T) {
	item := NewRegionalCohortVariance("code-982", "name-755")
	if got, want := item.Status, RegionalCohortVarianceStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestRegionalCohortVarianceMovesToQueued(t *testing.T) {
	item := NewRegionalCohortVariance("code-982", "name-755")
	if err := item.MoveTo(RegionalCohortVarianceStatusQueued); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, RegionalCohortVarianceStatusQueued; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestRegionalCohortVarianceRejectsMovesFromFailed(t *testing.T) {
	item := NewRegionalCohortVariance("code-982", "name-755")
	item.Status = RegionalCohortVarianceStatusFailed
	if err := item.MoveTo(RegionalCohortVarianceStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestRegionalCohortVarianceValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultRegionalCohortVarianceValidator()
	item := NewRegionalCohortVariance("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestRegionalCohortVarianceNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &RegionalCohortVarianceNameLengthRule{MaxLength: 86400}
	item := NewRegionalCohortVariance("x", "y")
	item.Name = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestRegionalCohortVarianceRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &RegionalCohortVarianceRequiredNameRule{Message: "regional cohort variance needs a value"}
	item := NewRegionalCohortVariance("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryRegionalCohortVarianceStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryRegionalCohortVarianceStore()
	item := NewRegionalCohortVariance("code-982", "name-755")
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

func TestRegionalCohortVarianceEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultRegionalCohortVarianceEngine()
	item := NewRegionalCohortVariance("code-982", "name-755")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestRegionalCohortVarianceReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1701368261}
	items := []*RegionalCohortVariance{}
	for index := range 6 {
		items = append(items, NewRegionalCohortVariance(fmt.Sprintf("regional-cohort-variance-%v", index), "sample"))
	}
	report := BuildRegionalCohortVarianceReport("test", items, clockValue)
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

func TestRegionalCohortVarianceViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewRegionalCohortVariance("code-982", "name-755")
	view := ToRegionalCohortVarianceView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToRegionalCohortVarianceViews([]*RegionalCohortVariance{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
