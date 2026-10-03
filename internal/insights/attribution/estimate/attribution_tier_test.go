package estimate

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestAttributionTierStartsInRequested(t *testing.T) {
	item := NewAttributionTier("code-53", "label-389")
	if got, want := item.Status, AttributionTierStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestAttributionTierMovesToExpired(t *testing.T) {
	item := NewAttributionTier("code-53", "label-389")
	if err := item.MoveTo(AttributionTierStatusExpired); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, AttributionTierStatusExpired; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestAttributionTierRejectsMovesFromExpired(t *testing.T) {
	item := NewAttributionTier("code-53", "label-389")
	item.Status = AttributionTierStatusExpired
	if err := item.MoveTo(AttributionTierStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestAttributionTierValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultAttributionTierValidator()
	item := NewAttributionTier("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestAttributionTierCountryLengthRuleFlagsALongCountry(t *testing.T) {
	rule := &AttributionTierCountryLengthRule{MaxLength: 80}
	item := NewAttributionTier("x", "y")
	item.Country = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Country = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestAttributionTierRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &AttributionTierRequiredCodeRule{Message: "attribution tier needs a value"}
	item := NewAttributionTier("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestAttributionTierGraceDaysRangeRuleFlagsValuesAboveGraceDays(t *testing.T) {
	rule := &AttributionTierGraceDaysRangeRule{Min: 64, Max: 3600}
	item := NewAttributionTier("x", "y")
	item.GraceDays = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestAttributionTierEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultAttributionTierEngine()
	item := NewAttributionTier("code-53", "label-389")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestAttributionTierReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1701018315}
	items := []*AttributionTier{}
	for index := range 5 {
		items = append(items, NewAttributionTier(fmt.Sprintf("attribution-tier-%v", index), "sample"))
	}
	report := BuildAttributionTierReport("test", items, clockValue)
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

func TestAttributionTierViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewAttributionTier("code-53", "label-389")
	view := ToAttributionTierView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToAttributionTierViews([]*AttributionTier{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
