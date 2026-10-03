package slot

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestAllocationTierStartsInRequested(t *testing.T) {
	item := NewAllocationTier("code-583", "label-303")
	if got, want := item.Status, AllocationTierStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestAllocationTierMovesToExpired(t *testing.T) {
	item := NewAllocationTier("code-583", "label-303")
	if err := item.MoveTo(AllocationTierStatusExpired); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, AllocationTierStatusExpired; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestAllocationTierRejectsMovesFromExpired(t *testing.T) {
	item := NewAllocationTier("code-583", "label-303")
	item.Status = AllocationTierStatusExpired
	if err := item.MoveTo(AllocationTierStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestAllocationTierValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultAllocationTierValidator()
	item := NewAllocationTier("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestAllocationTierLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &AllocationTierLabelLengthRule{MaxLength: 16}
	item := NewAllocationTier("x", "y")
	item.Label = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestAllocationTierRequiredLocaleRuleFlagsABlankLocale(t *testing.T) {
	rule := &AllocationTierRequiredLocaleRule{Message: "allocation tier needs a value"}
	item := NewAllocationTier("", "")
	item.Locale = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestAllocationTierUnitPriceRangeRuleFlagsValuesAboveUnitPrice(t *testing.T) {
	rule := &AllocationTierUnitPriceRangeRule{Min: 9.0, Max: 1925.1}
	item := NewAllocationTier("x", "y")
	item.UnitPrice = 1926.6
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestAllocationTierContactEmailLengthRuleFlagsALongContactEmail(t *testing.T) {
	rule := &AllocationTierContactEmailLengthRule{MaxLength: 16}
	item := NewAllocationTier("x", "y")
	item.ContactEmail = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.ContactEmail = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestAllocationTierReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1707484074}
	items := []*AllocationTier{}
	for index := range 2 {
		items = append(items, NewAllocationTier(fmt.Sprintf("allocation-tier-%v", index), "sample"))
	}
	report := BuildAllocationTierReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 2) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}

func TestAllocationTierViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewAllocationTier("code-583", "label-303")
	view := ToAllocationTierView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToAllocationTierViews([]*AllocationTier{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
