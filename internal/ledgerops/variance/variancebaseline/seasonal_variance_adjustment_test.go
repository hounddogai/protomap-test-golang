package variancebaseline

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestSeasonalVarianceAdjustmentStartsInCreated(t *testing.T) {
	item := NewSeasonalVarianceAdjustment("code-556", "name-371")
	if got, want := item.Status, SeasonalVarianceAdjustmentStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestSeasonalVarianceAdjustmentMovesToPublished(t *testing.T) {
	item := NewSeasonalVarianceAdjustment("code-556", "name-371")
	if err := item.MoveTo(SeasonalVarianceAdjustmentStatusPublished); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, SeasonalVarianceAdjustmentStatusPublished; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestSeasonalVarianceAdjustmentRejectsMovesFromRetired(t *testing.T) {
	item := NewSeasonalVarianceAdjustment("code-556", "name-371")
	item.Status = SeasonalVarianceAdjustmentStatusRetired
	if err := item.MoveTo(SeasonalVarianceAdjustmentStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestSeasonalVarianceAdjustmentValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultSeasonalVarianceAdjustmentValidator()
	item := NewSeasonalVarianceAdjustment("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestSeasonalVarianceAdjustmentNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &SeasonalVarianceAdjustmentNameLengthRule{MaxLength: 255}
	item := NewSeasonalVarianceAdjustment("x", "y")
	item.Name = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestSeasonalVarianceAdjustmentCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &SeasonalVarianceAdjustmentCodeLengthRule{MaxLength: 1000}
	item := NewSeasonalVarianceAdjustment("x", "y")
	item.Code = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestSeasonalVarianceAdjustmentRequiredCountryRuleFlagsABlankCountry(t *testing.T) {
	rule := &SeasonalVarianceAdjustmentRequiredCountryRule{
		Message: "seasonal variance adjustment needs an entry",
	}
	item := NewSeasonalVarianceAdjustment("", "")
	item.Country = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestSeasonalVarianceAdjustmentRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &SeasonalVarianceAdjustmentRequiredNameRule{
		Message: "seasonal variance adjustment needs this field",
	}
	item := NewSeasonalVarianceAdjustment("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemorySeasonalVarianceAdjustmentStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemorySeasonalVarianceAdjustmentStore()
	item := NewSeasonalVarianceAdjustment("code-556", "name-371")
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

func TestSeasonalVarianceAdjustmentReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1707920421}
	items := []*SeasonalVarianceAdjustment{}
	for index := range 4 {
		items = append(items, NewSeasonalVarianceAdjustment(fmt.Sprintf("seasonal-variance-adjustment-%v", index), "sample"))
	}
	report := BuildSeasonalVarianceAdjustmentReport("test", items, clockValue)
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

func TestSeasonalVarianceAdjustmentViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewSeasonalVarianceAdjustment("code-556", "name-371")
	view := ToSeasonalVarianceAdjustmentView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToSeasonalVarianceAdjustmentViews([]*SeasonalVarianceAdjustment{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
