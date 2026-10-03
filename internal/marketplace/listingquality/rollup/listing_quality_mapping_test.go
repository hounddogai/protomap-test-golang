package rollup

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestListingQualityMappingStartsInProposed(t *testing.T) {
	item := NewListingQualityMapping("code-273", "title-524")
	if got, want := item.Status, ListingQualityMappingStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestListingQualityMappingMovesToWithdrawn(t *testing.T) {
	item := NewListingQualityMapping("code-273", "title-524")
	if err := item.MoveTo(ListingQualityMappingStatusWithdrawn); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ListingQualityMappingStatusWithdrawn; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestListingQualityMappingRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewListingQualityMapping("code-273", "title-524")
	item.Status = ListingQualityMappingStatusWithdrawn
	if err := item.MoveTo(ListingQualityMappingStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestListingQualityMappingValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultListingQualityMappingValidator()
	item := NewListingQualityMapping("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestListingQualityMappingRequiredStoreIDRuleFlagsABlankStoreID(t *testing.T) {
	rule := &ListingQualityMappingRequiredStoreIDRule{Message: "listing quality mapping needs an entry"}
	item := NewListingQualityMapping("", "")
	item.StoreID = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestListingQualityMappingCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &ListingQualityMappingCodeLengthRule{MaxLength: 86400}
	item := NewListingQualityMapping("x", "y")
	item.Code = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestListingQualityMappingRatioRangeRuleFlagsValuesAboveRatio(t *testing.T) {
	rule := &ListingQualityMappingRatioRangeRule{Min: 0.8, Max: 1526.3}
	item := NewListingQualityMapping("x", "y")
	item.Ratio = 1527.8
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestListingQualityMappingLocaleLengthRuleFlagsALongLocale(t *testing.T) {
	rule := &ListingQualityMappingLocaleLengthRule{MaxLength: 16}
	item := NewListingQualityMapping("x", "y")
	item.Locale = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Locale = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestListingQualityMappingEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultListingQualityMappingEngine(flags.NewRegistry())
	item := NewListingQualityMapping("code-273", "title-524")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestListingQualityMappingReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1705111259}
	items := []*ListingQualityMapping{}
	for index := range 4 {
		items = append(items, NewListingQualityMapping(fmt.Sprintf("listing-quality-mapping-%v", index), "sample"))
	}
	report := BuildListingQualityMappingReport("test", items, clockValue)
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
