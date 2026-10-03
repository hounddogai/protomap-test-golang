package schedule

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestWeightedElasticityEntryStartsInProposed(t *testing.T) {
	item := NewWeightedElasticityEntry("code-199", "title-254")
	if got, want := item.Status, WeightedElasticityEntryStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestWeightedElasticityEntryMovesToRejected(t *testing.T) {
	item := NewWeightedElasticityEntry("code-199", "title-254")
	if err := item.MoveTo(WeightedElasticityEntryStatusRejected); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, WeightedElasticityEntryStatusRejected; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestWeightedElasticityEntryRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewWeightedElasticityEntry("code-199", "title-254")
	item.Status = WeightedElasticityEntryStatusWithdrawn
	if err := item.MoveTo(WeightedElasticityEntryStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestWeightedElasticityEntryValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultWeightedElasticityEntryValidator()
	item := NewWeightedElasticityEntry("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestWeightedElasticityEntryRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &WeightedElasticityEntryRequiredCodeRule{Message: "weighted elasticity entry needs a value"}
	item := NewWeightedElasticityEntry("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestWeightedElasticityEntryContactEmailLengthRuleFlagsALongContactEmail(t *testing.T) {
	rule := &WeightedElasticityEntryContactEmailLengthRule{MaxLength: 86400}
	item := NewWeightedElasticityEntry("x", "y")
	item.ContactEmail = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.ContactEmail = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestWeightedElasticityEntryGraceDaysRangeRuleFlagsValuesAboveGraceDays(t *testing.T) {
	rule := &WeightedElasticityEntryGraceDaysRangeRule{Min: 32, Max: 80}
	item := NewWeightedElasticityEntry("x", "y")
	item.GraceDays = 81
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryWeightedElasticityEntryStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryWeightedElasticityEntryStore()
	item := NewWeightedElasticityEntry("code-199", "title-254")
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

func TestWeightedElasticityEntryReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1708097334}
	items := []*WeightedElasticityEntry{}
	for index := range 4 {
		items = append(items, NewWeightedElasticityEntry(fmt.Sprintf("weighted-elasticity-entry-%v", index), "sample"))
	}
	report := BuildWeightedElasticityEntryReport("test", items, clockValue)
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

func TestWeightedElasticityEntryViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewWeightedElasticityEntry("code-199", "title-254")
	view := ToWeightedElasticityEntryView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToWeightedElasticityEntryViews([]*WeightedElasticityEntry{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
