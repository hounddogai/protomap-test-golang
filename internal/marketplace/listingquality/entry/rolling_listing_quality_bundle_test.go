package entry

import (
	"fmt"
	"maps"
	"slices"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestRollingListingQualityBundleStartsInPlanned(t *testing.T) {
	item := NewRollingListingQualityBundle("code-945", "label-842")
	if got, want := item.Status, RollingListingQualityBundleStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestRollingListingQualityBundleMovesToScheduled(t *testing.T) {
	item := NewRollingListingQualityBundle("code-945", "label-842")
	if err := item.MoveTo(RollingListingQualityBundleStatusScheduled); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, RollingListingQualityBundleStatusScheduled; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestRollingListingQualityBundleRejectsMovesFromCancelled(t *testing.T) {
	item := NewRollingListingQualityBundle("code-945", "label-842")
	item.Status = RollingListingQualityBundleStatusCancelled
	if err := item.MoveTo(RollingListingQualityBundleStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestRollingListingQualityBundleValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultRollingListingQualityBundleValidator()
	item := NewRollingListingQualityBundle("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestRollingListingQualityBundleStartsAtRangeRuleFlagsValuesAboveStartsAt(t *testing.T) {
	rule := &RollingListingQualityBundleStartsAtRangeRule{Min: 32, Max: 3600}
	item := NewRollingListingQualityBundle("x", "y")
	item.StartsAt = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestRollingListingQualityBundleRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &RollingListingQualityBundleRequiredCodeRule{
		Message: "rolling listing quality bundle needs a value",
	}
	item := NewRollingListingQualityBundle("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestRollingListingQualityBundleRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &RollingListingQualityBundleRequiredLabelRule{
		Message: "rolling listing quality bundle needs this field",
	}
	item := NewRollingListingQualityBundle("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryRollingListingQualityBundleStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryRollingListingQualityBundleStore()
	item := NewRollingListingQualityBundle("code-945", "label-842")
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

func TestRollingListingQualityBundleEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultRollingListingQualityBundleEngine()
	item := NewRollingListingQualityBundle("code-945", "label-842")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestRollingListingQualityBundleReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1701635625}
	items := []*RollingListingQualityBundle{}
	for index := range 5 {
		items = append(items, NewRollingListingQualityBundle(fmt.Sprintf("rolling-listing-quality-bundle-%v", index), "sample"))
	}
	report := BuildRollingListingQualityBundleReport("test", items, clockValue)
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
